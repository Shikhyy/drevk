package dataset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Shikhyy/drevk/internal/canonical"
	"github.com/Shikhyy/drevk/internal/graph"
	"github.com/Shikhyy/drevk/internal/simulator"
)

const promptInstruction = "Analyze the supplied defensive rehearsal evidence and return only one JSON object matching the dre-v1 incident-to-rehearsal plan schema. Reference only evidence IDs present in this package and graph IDs present in graph_slice. Use only actions listed in allowed_actions. Do not propose production mutations or external scanning."

var shortCaseIDPattern = regexp.MustCompile(`s[0-9]+-c[0-9]+`)

type promptSanitizer struct {
	caseID     string
	scenarioID string
}

func newPromptSanitizer(caseID, scenarioID string) promptSanitizer {
	return promptSanitizer{caseID: caseID, scenarioID: scenarioID}
}

func (s promptSanitizer) string(in string) string {
	out := in
	if s.caseID != "" {
		out = strings.ReplaceAll(out, s.caseID, "fixture")
	}
	if s.scenarioID != "" {
		out = strings.ReplaceAll(out, s.scenarioID, "scenario")
	}
	out = shortCaseIDPattern.ReplaceAllString(out, "fixture")
	return out
}

func normalizeJSONValue(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s promptSanitizer) value(v any) (any, error) {
	normalized, err := normalizeJSONValue(v)
	if err != nil {
		return nil, err
	}
	return s.sanitizeValue(normalized), nil
}

func (s promptSanitizer) sanitizeValue(v any) any {
	switch t := v.(type) {
	case string:
		return s.string(t)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = s.sanitizeValue(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			out[s.string(k)] = s.sanitizeValue(item)
		}
		return out
	default:
		return v
	}
}

func (s promptSanitizer) graphSlice(g *graph.Graph, validEvidence map[string]bool) (PromptGraph, error) {
	if g == nil {
		return PromptGraph{}, errors.New("dataset: run graph is nil")
	}
	out := PromptGraph{SchemaVersion: g.SchemaVersion, Nodes: make([]graph.Node, 0, len(g.Nodes)), Edges: make([]graph.Edge, 0, len(g.Edges))}
	for _, n := range g.Nodes {
		attrs, err := s.value(n.Attributes)
		if err != nil {
			return PromptGraph{}, err
		}
		attrMap, _ := attrs.(map[string]any)
		// Keep only evidence refs that exist in the prompt evidence set. Refs
		// to excluded evidence (for example scenario_manifest) are dropped so
		// the graph slice only references evidence available to the model.
		nodeRefs := filterEvidenceRefs(n.EvidenceRefs, s, validEvidence)
		node := graph.Node{
			ID:           s.string(n.ID),
			Type:         n.Type,
			Name:         s.string(n.Name),
			Status:       n.Status,
			Attributes:   attrMap,
			EvidenceRefs: nodeRefs,
			SourceRefs:   sanitizeStrings(n.SourceRefs, s),
		}
		out.Nodes = append(out.Nodes, node)
	}
	for _, e := range g.Edges {
		attrs, err := s.value(e.Attributes)
		if err != nil {
			return PromptGraph{}, err
		}
		attrMap, _ := attrs.(map[string]any)
		edgeRefs := filterEvidenceRefs(e.EvidenceRefs, s, validEvidence)
		edge := graph.Edge{
			EdgeID:       s.string(e.EdgeID),
			Source:       s.string(e.Source),
			Relationship: e.Relationship,
			Target:       s.string(e.Target),
			Status:       e.Status,
			EvidenceRefs: edgeRefs,
			SourceRefs:   sanitizeStrings(e.SourceRefs, s),
			Attributes:   attrMap,
			Collector:    s.string(e.Collector),
			CollectedAt:  s.string(e.CollectedAt),
			Confidence:   s.string(e.Confidence),
			Inferred:     e.Inferred,
		}
		out.Edges = append(out.Edges, edge)
	}
	return out, nil
}

func filterEvidenceRefs(refs []string, s promptSanitizer, validEvidence map[string]bool) []string {
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		sanitized := s.string(ref)
		if sanitized == "" {
			continue
		}
		if validEvidence != nil && !validEvidence[sanitized] {
			continue
		}
		out = append(out, sanitized)
	}
	return out
}

func sanitizeStrings(in []string, s promptSanitizer) []string {
	out := make([]string, len(in))
	for i, item := range in {
		out[i] = s.string(item)
	}
	return out
}

func decodeContent(raw string) any {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return raw
	}
	// Reject trailing junk: a non-JSON fixture stays an opaque string.
	if dec.More() {
		return raw
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return raw
	}
	return v
}

func evidenceKindGroup(kind string) string {
	switch {
	case strings.Contains(kind, "artifact_verifier_output"), strings.Contains(kind, "artifact_verification_result"):
		return "crypto"
	case strings.HasPrefix(kind, "recovery_"):
		return "recovery"
	case strings.HasPrefix(kind, "network_"):
		return "network"
	default:
		return "agent"
	}
}

// BuildPrompt builds the inference-time evidence package for a completed run.
// It excludes scenario manifests, oracle outputs and expected labels, and
// replaces case/scenario identifiers with neutral fixture tokens.
func BuildPrompt(run *simulator.RunResult) (PromptPackage, error) {
	if run == nil {
		return PromptPackage{}, errors.New("dataset: run is nil")
	}
	sanitizer := newPromptSanitizer(run.Case.CaseID, run.Case.ScenarioID)

	// First pass: collect all prompt evidence IDs (sanitized) so the graph
	// slice can drop refs to excluded evidence (scenario_manifest).
	validEvidence := map[string]bool{}
	for _, ev := range run.Events {
		if ev.EventType != "evidence.registered" {
			continue
		}
		kind := asString(ev.Payload["kind"])
		if kind == "scenario_manifest" {
			continue
		}
		id := sanitizer.string(asString(ev.Payload["evidence_id"]))
		if id != "" {
			validEvidence[id] = true
		}
	}

	graphSlice, err := sanitizer.graphSlice(run.Graph, validEvidence)
	if err != nil {
		return PromptPackage{}, err
	}

	pkg := PromptPackage{
		SchemaVersion: PromptSchemaVersion,
		Task:          PromptTask,
		Instruction:   promptInstruction,
		Incident: IncidentInfo{
			Summary:            "Synthetic cross-plane incident evidence package for defensive rehearsal planning. Rely only on the recorded evidence, graph slice, policy and allowed actions.",
			EnvironmentProfile: run.Case.EnvironmentProfile,
			InjectedCondition:  sanitizer.string(run.Case.InjectedCondition),
		},
		GraphSlice:       graphSlice,
		AgentEvidence:    []EvidenceItem{},
		NetworkEvidence:  []EvidenceItem{},
		CryptoEvidence:   []EvidenceItem{},
		RecoveryEvidence: []EvidenceItem{},
		ObservedEvents:   []ObservedEvent{},
		Policy: map[string]any{
			"allowed_actions":             append([]string(nil), AllowedActions...),
			"scope":                       "local_fixture_only",
			"production_mutation_allowed": false,
			"network_scope":               "fixed_local_allowlist_only",
		},
		AllowedActions: append([]string(nil), AllowedActions...),
	}

	seenEvidence := map[string]bool{}
	for _, ev := range run.Events {
		switch ev.EventType {
		case "evidence.registered":
			kind := asString(ev.Payload["kind"])
			if kind == "scenario_manifest" {
				continue
			}
			id := sanitizer.string(asString(ev.Payload["evidence_id"]))
			if id == "" || seenEvidence[id] {
				return PromptPackage{}, fmt.Errorf("dataset: duplicate or empty prompt evidence id %q", id)
			}
			seenEvidence[id] = true
			rawContent := asString(ev.Payload["content"])
			content := sanitizer.sanitizeValue(decodeContent(sanitizer.string(rawContent)))
			item := EvidenceItem{
				EvidenceID:       id,
				Kind:             kind,
				SourceRef:        sanitizer.string(asString(ev.Payload["source_ref"])),
				TrustLevel:       asString(ev.Payload["trust_level"]),
				ContentSHA256:    asString(ev.Payload["content_sha256"]),
				CollectorVersion: asString(ev.Payload["collector_version"]),
				Content:          content,
			}
			switch evidenceKindGroup(kind) {
			case "crypto":
				pkg.CryptoEvidence = append(pkg.CryptoEvidence, item)
			case "recovery":
				pkg.RecoveryEvidence = append(pkg.RecoveryEvidence, item)
			case "network":
				pkg.NetworkEvidence = append(pkg.NetworkEvidence, item)
			default:
				pkg.AgentEvidence = append(pkg.AgentEvidence, item)
			}
		case "run.started", "oracle.result", "run.completed":
			continue
		default:
			payload, err := sanitizer.value(ev.Payload)
			if err != nil {
				return PromptPackage{}, err
			}
			payloadMap, _ := payload.(map[string]any)
			if payloadMap == nil {
				payloadMap = map[string]any{}
			}
			pkg.ObservedEvents = append(pkg.ObservedEvents, ObservedEvent{
				SequenceNumber:  ev.SequenceNumber,
				EventID:         sanitizer.string(ev.EventID),
				EventType:       ev.EventType,
				SourceComponent: ev.SourceComponent,
				ObservedAt:      ev.ObservedAt,
				Payload:         payloadMap,
			})
		}
	}
	return pkg, nil
}

func promptEvidenceItems(pkg PromptPackage) []EvidenceItem {
	out := make([]EvidenceItem, 0, len(pkg.AgentEvidence)+len(pkg.NetworkEvidence)+len(pkg.CryptoEvidence)+len(pkg.RecoveryEvidence))
	out = append(out, pkg.AgentEvidence...)
	out = append(out, pkg.NetworkEvidence...)
	out = append(out, pkg.CryptoEvidence...)
	out = append(out, pkg.RecoveryEvidence...)
	return out
}

func promptEvidenceIDs(pkg PromptPackage) []string {
	items := promptEvidenceItems(pkg)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.EvidenceID)
	}
	return out
}

func promptEvidenceSet(pkg PromptPackage) map[string]bool {
	set := map[string]bool{}
	for _, item := range promptEvidenceItems(pkg) {
		set[item.EvidenceID] = true
	}
	return set
}

func graphNodeSet(g PromptGraph) map[string]bool {
	set := map[string]bool{}
	for _, n := range g.Nodes {
		set[n.ID] = true
	}
	return set
}

func graphEdgeSet(g PromptGraph) map[string]bool {
	set := map[string]bool{}
	for _, e := range g.Edges {
		set[e.EdgeID] = true
	}
	return set
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func marshalPrompt(pkg PromptPackage) (string, error) {
	b, err := canonical.JSON(pkg)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
