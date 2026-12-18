package graph

import (
	"testing"
)

const sampleCompose = `
services:
  app:
    image: drevk/sample-app:test
    depends_on:
      - gateway
    networks: [edge]
    read_only: true
  gateway:
    image: drevk/mcp-gateway:test
    networks: [edge]
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
  sidecar:
    image: drevk/sidecar:test
    network_mode: host
    privileged: true
    pid: host
    networks: [edge]
networks:
  edge:
    internal: true
`

func TestParseComposeBuildsDeclaredAndInferredEdges(t *testing.T) {
	g, err := ParseCompose([]byte(sampleCompose), "lab/compose.yaml", "2026-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("ParseCompose: %v", err)
	}
	if err := g.Validate(); err != nil {
		t.Fatalf("graph invalid: %v", err)
	}
	if len(g.Sources) != 1 || g.Sources[0].Kind != "docker_compose" {
		t.Fatalf("expected compose source provenance: %+v", g.Sources)
	}
	ids := g.NodeIDs()
	for _, want := range []string{"svc-app", "svc-gateway", "svc-sidecar", "net-edge"} {
		if !ids[want] {
			t.Fatalf("missing node %s in %v", want, ids)
		}
	}
	foundDeclared, foundInferred := false, false
	for _, e := range g.Edges {
		if e.Source == "svc-app" && e.Target == "svc-gateway" && e.Relationship == RelDependsOn {
			foundDeclared = true
			if e.Status != StatusDeclared || e.Inferred {
				t.Fatalf("depends_on must be declared/observed not inferred: %+v", e)
			}
		}
		if e.Relationship == RelCommunicatesWith {
			foundInferred = true
			if e.Status != StatusInferred || !e.Inferred {
				t.Fatalf("network sharing must be labelled inferred: %+v", e)
			}
			if e.Collector != ComposeCollectorVersion || len(e.EvidenceRefs) == 0 {
				t.Fatalf("edge missing provenance: %+v", e)
			}
		}
	}
	if !foundDeclared || !foundInferred {
		t.Fatalf("declared=%v inferred=%v edges=%+v", foundDeclared, foundInferred, g.Edges)
	}
	if len(g.Warnings) < 3 {
		t.Fatalf("expected warnings for socket mount, host network, privileged/pid: %v", g.Warnings)
	}
}

func TestGraphValidateCatchesBadReferencesAndInferredMislabel(t *testing.T) {
	g := &Graph{
		SchemaVersion: "drevk.graph.v1",
		Nodes:         []Node{{ID: "a", Type: NodeService, Name: "a", Status: StatusDeclared, EvidenceRefs: []string{"ev"}}},
		Edges: []Edge{{
			EdgeID: "e", Source: "a", Target: "missing", Relationship: RelCalls, Status: StatusObserved,
			EvidenceRefs: []string{"ev"}, Collector: "test", Confidence: "high",
		}},
	}
	if err := g.Validate(); err == nil {
		t.Fatal("expected missing target error")
	}
	g.Edges[0].Target = "a"
	g.Edges[0].Status = StatusInferred
	if err := g.Validate(); err == nil {
		t.Fatal("expected inferred status without inferred=true to fail")
	}
	g.Edges[0].Inferred = true
	if err := g.Validate(); err != nil {
		t.Fatalf("valid graph failed: %v", err)
	}
}
