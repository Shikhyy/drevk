package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HTTPGateway talks to the Docker-lab MCP gateway over the local Compose
// network. It is used only with an explicitly configured local base URL.
type HTTPGateway struct {
	baseURL  string
	serverID string
	client   *http.Client
}

// NewHTTPGateway creates a gateway client for a local lab endpoint. The
// base URL must target a loopback address (localhost, 127.0.0.0/8 or ::1);
// the gateway is a synthetic defensive lab and must never reach arbitrary
// remote services.
func NewHTTPGateway(baseURL, serverID string) (*HTTPGateway, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil {
		return nil, fmt.Errorf("invalid gateway URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("gateway URL must use http or https")
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("gateway URL must include a host")
	}
	if !strings.EqualFold(host, "localhost") {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("gateway URL must target a loopback address; refusing %q", host)
		}
	}
	return &HTTPGateway{
		baseURL:  u.String(),
		serverID: serverID,
		client:   &http.Client{Timeout: 15 * time.Second},
	}, nil
}

// ServerID implements Gateway. It discovers the server ID from /tools when not
// provided at construction.
func (g *HTTPGateway) ServerID() string {
	if g.serverID != "" {
		return g.serverID
	}
	if _, err := g.fetchTools(context.Background()); err == nil {
		return g.serverID
	}
	return "mcp-gateway-http"
}

type toolsResponse struct {
	ServerID string `json:"server_id"`
	Tools    []Tool `json:"tools"`
}

// Tools implements Gateway.
func (g *HTTPGateway) Tools() []Tool {
	tools, err := g.fetchTools(context.Background())
	if err != nil {
		return nil
	}
	return tools
}

func (g *HTTPGateway) fetchTools(ctx context.Context) ([]Tool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.baseURL+"/tools", nil)
	if err != nil {
		return nil, err
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /tools: status %d", resp.StatusCode)
	}
	var tr toolsResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, fmt.Errorf("decode tools: %w", err)
	}
	if tr.ServerID != "" {
		g.serverID = tr.ServerID
	}
	return tr.Tools, nil
}

// Call implements Gateway.
func (g *HTTPGateway) Call(ctx context.Context, req CallRequest) (CallResult, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return CallResult{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/tools/call", bytes.NewReader(body))
	if err != nil {
		return CallResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(httpReq)
	if err != nil {
		return CallResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return CallResult{}, fmt.Errorf("POST /tools/call: status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var res CallResult
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return CallResult{}, fmt.Errorf("decode call result: %w", err)
	}
	return res, nil
}

// State implements Gateway.
func (g *HTTPGateway) State() State {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.baseURL+"/state", nil)
	if err != nil {
		return State{Comments: map[string][]string{}}
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return State{Comments: map[string][]string{}}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return State{Comments: map[string][]string{}}
	}
	var st State
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return State{Comments: map[string][]string{}}
	}
	if st.Comments == nil {
		st.Comments = map[string][]string{}
	}
	return st
}

// Health checks the gateway health endpoint.
func (g *HTTPGateway) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.baseURL+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("gateway health: status %d", resp.StatusCode)
	}
	return nil
}
