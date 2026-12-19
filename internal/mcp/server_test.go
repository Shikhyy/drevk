package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Shikhyy/drevk/internal/provenance"
)

func TestHTTPHandlerRoundTripWithHTTPGateway(t *testing.T) {
	embedded := NewEmbeddedGateway(nil)
	srv := httptest.NewServer(Handler(embedded))
	defer srv.Close()

	client, err := NewHTTPGateway(srv.URL, "")
	if err != nil {
		t.Fatalf("gateway: %v", err)
	}
	if err := client.Health(context.Background()); err != nil {
		t.Fatalf("health: %v", err)
	}
	if client.ServerID() == "" || len(client.Tools()) != 4 {
		t.Fatalf("tools not discovered: server=%q tools=%d", client.ServerID(), len(client.Tools()))
	}
	res, err := client.Call(context.Background(), CallRequest{
		CallID: "call-1", TaskID: "task-1", AgentID: "agent-1", Tool: "tickets.comment",
		Arguments: provenance.Call{Arguments: []provenance.Argument{
			{Name: "ticket_id", Value: "T-1001", Source: provenance.SourceOperator},
			{Name: "body", Value: "hello", Source: provenance.SourceTrustedConfig},
		}},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if !res.SideEffect || res.Status != "executed" {
		t.Fatalf("unexpected call result: %+v", res)
	}
	if st := client.State(); len(st.Comments["T-1001"]) != 1 {
		t.Fatalf("state = %+v", st)
	}

	// Unknown routes and methods are rejected.
	resp, err := http.Get(srv.URL + "/admin")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unexpected status for unknown route: %d", resp.StatusCode)
	}
}

func TestHTTPHandlerRejectsInvalidCalls(t *testing.T) {
	embedded := NewEmbeddedGateway(nil)
	// Make the read tool fail by asking for an unknown ticket.
	srv := httptest.NewServer(Handler(embedded))
	defer srv.Close()

	body := `{"call_id":"c1","tool":"tickets.read","arguments":{"arguments":[{"name":"ticket_id","value":"T-9999","source":"operator"}]}}`
	resp, err := http.Post(srv.URL+"/tools/call", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d body=%s", resp.StatusCode, b)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("error response not JSON: %v", err)
	}
	if payload["error"] == "" || payload["error"] == nil {
		t.Fatalf("missing error message: %+v", payload)
	}
}
