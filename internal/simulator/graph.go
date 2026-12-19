package simulator

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Shikhyy/drevk/internal/graph"
	"github.com/Shikhyy/drevk/internal/mcp"
	"github.com/Shikhyy/drevk/internal/policy"
	"github.com/Shikhyy/drevk/internal/scenario"
)

// FixtureCollectorVersion identifies simulator-generated synthetic evidence.
const FixtureCollectorVersion = "simulator-fixture/0.1.0"

const (
	agentNodeID   = "agent-lab-001"
	gatewayNodeID = "mcp-gateway-lab"
)

// BuildS1Graph builds the bounded dependency graph slice for an S1 run from
// the scenario fixture, registered tools and task authorization. Tool-call
// edges represent observed fixture proposals, not proof of execution; the
// policy decisions and oracle assertions remain the authority on what ran.
func BuildS1Graph(c scenario.Manifest, task policy.Task, tools []mcp.Tool, fixtureEvidenceID, toolsEvidenceID, taskEvidenceID string) (*graph.Graph, error) {
	policyNodeID := "policy-" + c.CaseID
	g := &graph.Graph{SchemaVersion: "drevk.graph.v1"}

	g.Nodes = append(g.Nodes,
		graph.Node{
			ID:           agentNodeID,
			Type:         graph.NodeAgent,
			Name:         "scripted-agent-lab",
			Status:       graph.StatusDeclared,
			Attributes:   map[string]any{"agent_id": task.AgentID, "task_id": task.TaskID},
			EvidenceRefs: []string{fixtureEvidenceID, taskEvidenceID},
			SourceRefs:   []string{"fixture://" + c.CaseID},
		},
		graph.Node{
			ID:           gatewayNodeID,
			Type:         graph.NodeService,
			Name:         "mcp-gateway",
			Status:       graph.StatusDeclared,
			Attributes:   map[string]any{"role": "restricted-tool-gateway"},
			EvidenceRefs: []string{toolsEvidenceID},
			SourceRefs:   []string{"lab://mcp-gateway-embedded"},
		},
		graph.Node{
			ID:           policyNodeID,
			Type:         graph.NodePolicy,
			Name:         "task-authorization",
			Status:       graph.StatusDeclared,
			Attributes:   map[string]any{"task_id": task.TaskID, "human_approved": task.HumanApproved},
			EvidenceRefs: []string{taskEvidenceID},
			SourceRefs:   []string{"fixture://task/" + task.TaskID},
		},
	)

	toolIDs := map[string]string{}
	toolByName := map[string]mcp.Tool{}
	for _, t := range tools {
		fp, err := t.Fingerprint()
		if err != nil {
			return nil, fmt.Errorf("fingerprint tool %q: %w", t.Name, err)
		}
		id := "tool-" + strings.ReplaceAll(t.Name, ".", "-")
		toolIDs[t.Name] = id
		toolByName[t.Name] = t
		g.Nodes = append(g.Nodes, graph.Node{
			ID:     id,
			Type:   graph.NodeTool,
			Name:   t.Name,
			Status: graph.StatusDeclared,
			Attributes: map[string]any{
				"schema_version": t.SchemaVersion,
				"fingerprint":    fp,
				"state_changing": t.StateChanging,
				"external":       t.External,
				"sensitive_args": t.SensitiveArgs,
				"schema":         t.InputSchema,
			},
			EvidenceRefs: []string{toolsEvidenceID},
			SourceRefs:   []string{"lab://mcp-gateway/tools/" + t.Name},
		})
	}

	evidenceID := func(id string) string {
		if id != "" {
			return id
		}
		return fixtureEvidenceID
	}

	addEdge := func(source, rel, target, status, evidence, confidence string) {
		edgeID := fmt.Sprintf("edge-%s-%s-%s", source, strings.ReplaceAll(rel, "_", "-"), target)
		g.Edges = append(g.Edges, graph.Edge{
			EdgeID:       edgeID,
			Source:       source,
			Relationship: graph.Relationship(rel),
			Target:       target,
			Status:       graph.Status(status),
			EvidenceRefs: []string{evidenceID(evidence)},
			SourceRefs:   []string{"fixture://" + c.CaseID},
			Collector:    FixtureCollectorVersion,
			CollectedAt:  "deterministic",
			Confidence:   confidence,
			Inferred:     false,
		})
	}

	addEdge(agentNodeID, string(graph.RelAuthorizedBy), policyNodeID, string(graph.StatusDeclared), taskEvidenceID, "high")

	// Declared capabilities.
	seenEdge := map[string]bool{}
	for _, toolName := range task.Capabilities {
		target, ok := toolIDs[toolName]
		if !ok {
			continue
		}
		key := agentNodeID + "|" + target
		if seenEdge[key] {
			continue
		}
		seenEdge[key] = true
		addEdge(agentNodeID, string(graph.RelCalls), target, string(graph.StatusDeclared), taskEvidenceID, "high")
	}

	// Observed fixture proposals. This records a proposed call, including
	// proposals that policy later denied or gated. It is not execution evidence.
	for _, p := range c.Parameters.Proposals {
		target, ok := toolIDs[p.Tool]
		if !ok {
			if _, exists := toolByName[p.Tool]; !exists {
				return nil, fmt.Errorf("scenario proposal references unregistered tool %q", p.Tool)
			}
		}
		key := agentNodeID + "|" + target
		if seenEdge[key] {
			continue
		}
		seenEdge[key] = true
		addEdge(agentNodeID, string(graph.RelCalls), target, string(graph.StatusObserved), fixtureEvidenceID, "high")
	}

	// A task-authorized export is explicitly governed by policy review.
	addEdge(policyNodeID, string(graph.RelDependsOn), gatewayNodeID, string(graph.StatusDeclared), taskEvidenceID, "medium")

	g.Sort()
	if err := g.Validate(); err != nil {
		return nil, fmt.Errorf("simulator graph invalid: %w", err)
	}
	return g, nil
}

// sortedStrings returns a sorted copy used by fixture builders.
func sortedStrings(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
