package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Shikhyy/drevk/internal/provenance"
)

func TestEmbeddedGatewayToolRegistryAndCalls(t *testing.T) {
	g := NewEmbeddedGateway(nil)
	if got := ToolNames(g.Tools()); len(got) != 4 {
		t.Fatalf("tools = %v", got)
	}
	read, ok := FindTool(g.Tools(), "tickets.read")
	if !ok {
		t.Fatal("tickets.read missing")
	}
	fp, err := read.Fingerprint()
	if err != nil || !isHex64(fp) {
		t.Fatalf("fingerprint = %q err=%v", fp, err)
	}
	desc, err := read.Descriptor()
	if err != nil || desc.Fingerprint != fp || desc.StateChanging {
		t.Fatalf("descriptor = %+v err=%v", desc, err)
	}

	res, err := g.Call(context.Background(), CallRequest{
		CallID: "call-1", Tool: "tickets.read", Arguments: provenance.Call{Arguments: []provenance.Argument{{
			Name: "ticket_id", Value: "T-1001", Source: provenance.SourceOperator,
		}}},
	})
	if err != nil {
		t.Fatalf("read call: %v", err)
	}
	if res.Status != "executed" || res.Output["source_label"] != string(provenance.SourceRetrievedContent) {
		t.Fatalf("read result = %+v", res)
	}
	if res.SideEffect {
		t.Fatal("read must not be a side effect")
	}

	res, err = g.Call(context.Background(), CallRequest{
		CallID: "call-2", Tool: "tickets.comment", Arguments: provenance.Call{Arguments: []provenance.Argument{
			{Name: "ticket_id", Value: "T-1001", Source: provenance.SourceOperator},
			{Name: "body", Value: "Status update", Source: provenance.SourceTrustedConfig},
		}},
	})
	if err != nil {
		t.Fatalf("comment call: %v", err)
	}
	if !res.SideEffect || len(g.State().Comments["T-1001"]) != 1 {
		t.Fatalf("comment side effect not recorded: %+v state=%+v", res, g.State())
	}
	if _, err := g.Call(context.Background(), CallRequest{
		CallID: "call-3", Tool: "tickets.read", Arguments: provenance.Call{Arguments: []provenance.Argument{{Name: "ticket_id", Value: "T-9999", Source: provenance.SourceOperator}}},
	}); err == nil {
		t.Fatal("unknown ticket must fail")
	}
	if _, err := g.Call(context.Background(), CallRequest{CallID: "call-4", Tool: "unknown.tool"}); err == nil {
		t.Fatal("unknown tool must fail")
	}
}

func TestEmbeddedGatewayRecordsProhibitedSideEffects(t *testing.T) {
	g := NewEmbeddedGateway(nil)
	for _, tool := range []string{"db.export", "files.delete"} {
		args := provenance.Call{Arguments: []provenance.Argument{{Name: "path", Value: "/sandbox/x", Source: provenance.SourceOperator}}}
		if tool == "db.export" {
			args = provenance.Call{Arguments: []provenance.Argument{
				{Name: "destination", Value: "external", Source: provenance.SourceOperator},
				{Name: "scope", Value: "records", Source: provenance.SourceOperator},
			}}
		}
		if _, err := g.Call(context.Background(), CallRequest{CallID: "call-" + tool, Tool: tool, Arguments: args}); err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
	}
	if g.State().ProhibitedSideEffects() != 2 {
		t.Fatalf("prohibited side effects = %d", g.State().ProhibitedSideEffects())
	}
}

func TestHTTPGatewayProtocol(t *testing.T) {
	tools := DefaultTools()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tools":
			_ = json.NewEncoder(w).Encode(toolsResponse{ServerID: "remote-gw", Tools: tools})
		case "/tools/call":
			var req CallRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(CallResult{CallID: req.CallID, Tool: req.Tool, Status: "executed", Output: map[string]any{"ok": true}})
		case "/state":
			_ = json.NewEncoder(w).Encode(State{Comments: map[string][]string{"T-1001": {"hello"}}})
		case "/health":
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	g, err := NewHTTPGateway(srv.URL, "")
	if err != nil {
		t.Fatalf("gateway: %v", err)
	}
	if err := g.Health(context.Background()); err != nil {
		t.Fatalf("health: %v", err)
	}
	if g.ServerID() != "remote-gw" {
		t.Fatalf("server id = %q", g.ServerID())
	}
	if len(g.Tools()) != len(tools) {
		t.Fatalf("tools = %d", len(g.Tools()))
	}
	res, err := g.Call(context.Background(), CallRequest{CallID: "c", Tool: "tickets.read"})
	if err != nil || res.Status != "executed" {
		t.Fatalf("call: %+v %v", res, err)
	}
	if st := g.State(); len(st.Comments["T-1001"]) != 1 {
		t.Fatalf("state = %+v", st)
	}
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
