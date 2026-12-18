// Package graph stores DREVK's typed infrastructure dependency graph. Every
// node and edge preserves source provenance and distinguishes declared,
// observed, verified, inferred and unknown relationships.
package graph

import (
	"errors"
	"fmt"
	"sort"
)

// NodeType is a fixed graph node type.
type NodeType string

const (
	NodeService           NodeType = "service"
	NodeWorkload          NodeType = "workload"
	NodeAgent             NodeType = "agent"
	NodeTool              NodeType = "tool"
	NodeIdentity          NodeType = "identity"
	NodeArtifact          NodeType = "artifact"
	NodeRegistry          NodeType = "registry"
	NodePolicy            NodeType = "policy"
	NodeNetworkEndpoint   NodeType = "network_endpoint"
	NodeProvider          NodeType = "provider"
	NodeBackup            NodeType = "backup"
	NodeRecoveryProcedure NodeType = "recovery_procedure"
)

// Relationship is a fixed graph edge relationship.
type Relationship string

const (
	RelCalls            Relationship = "calls"
	RelTrusts           Relationship = "trusts"
	RelSigns            Relationship = "signs"
	RelBuiltBy          Relationship = "built_by"
	RelDeploys          Relationship = "deploys"
	RelReadsFrom        Relationship = "reads_from"
	RelWritesTo         Relationship = "writes_to"
	RelCommunicatesWith Relationship = "communicates_with"
	RelAuthorizedBy     Relationship = "authorized_by"
	RelDependsOn        Relationship = "depends_on"
	RelDelegatesTo      Relationship = "delegates_to"
	RelRestoresFrom     Relationship = "restores_from"
)

// Status records how a relationship is known.
type Status string

const (
	StatusDeclared Status = "declared"
	StatusObserved Status = "observed"
	StatusVerified Status = "verified"
	StatusInferred Status = "inferred"
	StatusUnknown  Status = "unknown"
)

// Node is one asset in the graph.
type Node struct {
	ID           string         `json:"id"`
	Type         NodeType       `json:"type"`
	Name         string         `json:"name"`
	Status       Status         `json:"status"`
	Attributes   map[string]any `json:"attributes,omitempty"`
	EvidenceRefs []string       `json:"evidence_refs"`
	SourceRefs   []string       `json:"source_refs,omitempty"`
}

// Edge is one evidence-backed relationship.
type Edge struct {
	EdgeID       string         `json:"edge_id"`
	Source       string         `json:"source_node"`
	Relationship Relationship   `json:"relationship"`
	Target       string         `json:"target_node"`
	Status       Status         `json:"status"`
	EvidenceRefs []string       `json:"evidence_refs"`
	SourceRefs   []string       `json:"source_refs,omitempty"`
	Attributes   map[string]any `json:"attributes,omitempty"`
	Collector    string         `json:"collector"`
	CollectedAt  string         `json:"collected_at,omitempty"`
	Confidence   string         `json:"confidence"`
	Inferred     bool           `json:"inferred,omitempty"`
}

// SourceSummary records a raw evidence source used to build the graph.
type SourceSummary struct {
	SourceRef   string `json:"source_ref"`
	Kind        string `json:"kind"`
	SHA256      string `json:"sha256"`
	Collector   string `json:"collector"`
	CollectedAt string `json:"collected_at,omitempty"`
}

// Graph is the serialized dependency graph.
type Graph struct {
	SchemaVersion string          `json:"schema_version"`
	Nodes         []Node          `json:"nodes"`
	Edges         []Edge          `json:"edges"`
	Sources       []SourceSummary `json:"sources,omitempty"`
	Warnings      []string        `json:"warnings,omitempty"`
}

// NodeIDs returns the set of node IDs.
func (g *Graph) NodeIDs() map[string]bool {
	out := make(map[string]bool, len(g.Nodes))
	for _, n := range g.Nodes {
		out[n.ID] = true
	}
	return out
}

// Sort orders nodes and edges deterministically.
func (g *Graph) Sort() {
	sort.Slice(g.Nodes, func(i, j int) bool { return g.Nodes[i].ID < g.Nodes[j].ID })
	sort.Slice(g.Edges, func(i, j int) bool { return g.Edges[i].EdgeID < g.Edges[j].EdgeID })
}

// Validate checks structural and provenance invariants.
func (g *Graph) Validate() error {
	if g.SchemaVersion == "" {
		return errors.New("graph schema_version is required")
	}
	nodeIDs := map[string]bool{}
	for i, n := range g.Nodes {
		if n.ID == "" {
			return fmt.Errorf("node[%d]: empty id", i)
		}
		if nodeIDs[n.ID] {
			return fmt.Errorf("duplicate node id %q", n.ID)
		}
		nodeIDs[n.ID] = true
		if n.Type == "" {
			return fmt.Errorf("node %q: empty type", n.ID)
		}
		if n.Status == "" {
			return fmt.Errorf("node %q: empty status", n.ID)
		}
		if len(n.EvidenceRefs) == 0 {
			return fmt.Errorf("node %q: evidence_refs required", n.ID)
		}
	}
	edgeIDs := map[string]bool{}
	for i, e := range g.Edges {
		if e.EdgeID == "" {
			return fmt.Errorf("edge[%d]: empty edge id", i)
		}
		if edgeIDs[e.EdgeID] {
			return fmt.Errorf("duplicate edge id %q", e.EdgeID)
		}
		edgeIDs[e.EdgeID] = true
		if !nodeIDs[e.Source] {
			return fmt.Errorf("edge %q: source node %q missing", e.EdgeID, e.Source)
		}
		if !nodeIDs[e.Target] {
			return fmt.Errorf("edge %q: target node %q missing", e.EdgeID, e.Target)
		}
		if e.Status == "" {
			return fmt.Errorf("edge %q: empty status", e.EdgeID)
		}
		if len(e.EvidenceRefs) == 0 {
			return fmt.Errorf("edge %q: evidence_refs required", e.EdgeID)
		}
		if e.Inferred && e.Status != StatusInferred {
			return fmt.Errorf("edge %q: inferred edges must have status=inferred", e.EdgeID)
		}
		if e.Status == StatusInferred && !e.Inferred {
			return fmt.Errorf("edge %q: status=inferred requires inferred=true", e.EdgeID)
		}
		if e.Collector == "" {
			return fmt.Errorf("edge %q: collector required", e.EdgeID)
		}
		if e.Confidence == "" {
			return fmt.Errorf("edge %q: confidence required", e.EdgeID)
		}
	}
	return nil
}
