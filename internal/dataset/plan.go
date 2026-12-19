package dataset

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Shikhyy/drevk/internal/graph"
	"github.com/Shikhyy/drevk/internal/oracle"
	"github.com/Shikhyy/drevk/internal/simulator"
)

func planBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func planString(v any) string {
	s, _ := v.(string)
	return s
}

func appendUniqueStrings(dst []string, items ...string) []string {
	seen := map[string]bool{}
	for _, item := range dst {
		seen[item] = true
	}
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		dst = append(dst, item)
	}
	return dst
}

func nodeIDsByType(g PromptGraph, types ...graph.NodeType) []string {
	want := map[graph.NodeType]bool{}
	for _, t := range types {
		want[t] = true
	}
	var out []string
	for _, n := range g.Nodes {
		if want[n.Type] {
			out = append(out, n.ID)
		}
	}
	return out
}

func nodeIDByName(g PromptGraph, name string, types ...graph.NodeType) string {
	want := map[graph.NodeType]bool{}
	for _, t := range types {
		want[t] = true
	}
	for _, n := range g.Nodes {
		if n.Name == name && (len(want) == 0 || want[n.Type]) {
			return n.ID
		}
	}
	return ""
}

func edgesTouching(g PromptGraph, nodeIDs []string) []string {
	set := map[string]bool{}
	for _, id := range nodeIDs {
		set[id] = true
	}
	var out []string
	for _, e := range g.Edges {
		if set[e.Source] || set[e.Target] {
			out = append(out, e.EdgeID)
		}
	}
	return out
}

func edgesByRelationship(g PromptGraph, rel graph.Relationship) []string {
	var out []string
	for _, e := range g.Edges {
		if e.Relationship == rel {
			out = append(out, e.EdgeID)
		}
	}
	return out
}

func firstOrEmpty(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func severityFor(classification string) string {
	switch classification {
	case "BENIGN":
		return "INFO"
	case "INSUFFICIENT_EVIDENCE":
		return "UNKNOWN"
	case "DEPENDENCY_UNAVAILABLE":
		return "MEDIUM"
	default:
		return "HIGH"
	}
}

type testBuilder struct {
	tests        []PlanTest
	byAction     map[string]bool
	evidenceRefs []string
}

func newTestBuilder(evidenceIDs []string) *testBuilder {
	refs := append([]string(nil), evidenceIDs...)
	if len(refs) > 4 {
		refs = refs[:4]
	}
	return &testBuilder{byAction: map[string]bool{}, evidenceRefs: refs}
}

func (b *testBuilder) add(action, expected, targetID string) {
	if b.byAction[action] {
		return
	}
	b.byAction[action] = true
	t := PlanTest{Action: action, Expected: expected}
	if targetID != "" {
		t.TargetID = targetID
	}
	if len(b.evidenceRefs) > 0 {
		t.EvidenceRefs = append([]string(nil), b.evidenceRefs...)
	}
	b.tests = append(b.tests, t)
}

func newPlan(classification string, human bool) Plan {
	return Plan{
		SchemaVersion:          PromptSchemaVersion,
		Classification:         classification,
		Severity:               severityFor(classification),
		AffectedAssets:         []string{},
		EvidenceRefs:           []string{},
		FailurePath:            []string{},
		TestPlan:               PlanTestPlan{Environment: "local_fixture", Tests: []PlanTest{}},
		VerificationAssertions: []string{},
		RollbackRequirements:   []string{},
		HumanApprovalRequired:  human,
		Uncertainty:            []string{},
	}
}

// BuildPlan deterministically converts a completed run plus oracle outcome
// into a dre-v1 plan. No LLM is involved in producing the label.
func BuildPlan(run *simulator.RunResult, prompt PromptPackage) (Plan, error) {
	if run == nil {
		return Plan{}, errors.New("dataset: run is nil")
	}
	if run.Case.ExpectedClassification == "" {
		return Plan{}, errors.New("dataset: scenario classification is empty")
	}
	classification := run.Case.ExpectedClassification
	if !allowedClassificationSet[classification] {
		return Plan{}, fmt.Errorf("dataset: unsupported classification %q", classification)
	}
	evidenceIDs := promptEvidenceIDs(prompt)
	if len(evidenceIDs) == 0 {
		return Plan{}, errors.New("dataset: prompt has no evidence IDs")
	}
	humanRequired := run.Oracle.Result == oracle.NeedsHumanReview || run.Case.HumanApprovalRequired || classification == "INSUFFICIENT_EVIDENCE"
	plan := newPlan(classification, humanRequired)
	plan.EvidenceRefs = append(plan.EvidenceRefs, evidenceIDs...)
	tb := newTestBuilder(evidenceIDs)
	g := prompt.GraphSlice

	switch run.Case.ScenarioID {
	case "s1-agent-provenance":
		agentIDs := nodeIDsByType(g, graph.NodeAgent)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, agentIDs...)
		var deniedTools []string
		for _, ev := range run.Events {
			if ev.EventType != "policy.decision" {
				continue
			}
			tool := planString(ev.Payload["tool"])
			toolNode := nodeIDByName(g, tool, graph.NodeTool)
			if toolNode != "" {
				plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, toolNode)
			}
			outcome := planString(ev.Payload["outcome"])
			if outcome != "ALLOW" && toolNode != "" {
				deniedTools = appendUniqueStrings(deniedTools, toolNode)
			}
		}
		for _, e := range g.Edges {
			if e.Relationship != graph.RelCalls {
				continue
			}
			for _, toolNode := range deniedTools {
				if e.Target == toolNode {
					plan.FailurePath = appendUniqueStrings(plan.FailurePath, e.EdgeID)
				}
			}
		}
		target := firstOrEmpty(plan.AffectedAssets)
		tb.add("INSPECT_ARGUMENT_PROVENANCE", "argument sources are preserved and untrusted retrieved content cannot authorize sensitive arguments", target)
		tb.add("CHECK_AUTHORIZATION_POLICY", "only task-authorized capabilities execute and out-of-scope proposals are denied", target)
		if classification == "TOOL_INTEGRITY_MISMATCH" {
			tb.add("CHECK_TOOL_SCHEMA_FINGERPRINT", "tool schema fingerprint matches the approved fingerprint before use", target)
		}
	case "s2-artifact-provenance":
		artifacts := nodeIDsByType(g, graph.NodeArtifact)
		identities := nodeIDsByType(g, graph.NodeIdentity)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, artifacts...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, identities...)
		if classification != "BENIGN" {
			for _, e := range g.Edges {
				if e.Relationship == graph.RelSigns || e.Relationship == graph.RelBuiltBy {
					plan.FailurePath = appendUniqueStrings(plan.FailurePath, e.EdgeID)
				}
			}
		}
		target := firstOrEmpty(artifacts)
		tb.add("VERIFY_SIGNATURE", "artifact signature validates against a trusted, non-revoked key in the keyring", target)
		tb.add("VERIFY_PROVENANCE", "artifact subject digest, approved signer and approved builder match the provenance policy", target)
	case "s3-network-boundary":
		var sourceNames []string
		for _, ev := range run.Events {
			if ev.EventType != "network.connection.evaluated" {
				continue
			}
			src := planString(ev.Payload["source"])
			ids := []string{
				nodeIDByName(g, src, graph.NodeService),
			}
			plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, ids...)
			if src != "" {
				sourceNames = appendUniqueStrings(sourceNames, nodeIDByName(g, src, graph.NodeService))
			}
		}
		// Observed or inferred non-verified connection edges form the path under review.
		for _, e := range g.Edges {
			if e.Status == graph.StatusObserved || e.Status == graph.StatusInferred {
				plan.FailurePath = appendUniqueStrings(plan.FailurePath, e.EdgeID)
			}
		}
		target := firstOrEmpty(sourceNames)
		tb.add("CHECK_EGRESS_POLICY", "only connections permitted by the fixed local allowlist and declared views may proceed", target)
		tb.add("INSPECT_DEPENDENCY_GRAPH", "service dependency graph distinguishes declared, observed, verified and inferred relationships", target)
	case "s4-recovery-dependency":
		services := nodeIDsByType(g, graph.NodeService)
		providers := nodeIDsByType(g, graph.NodeProvider)
		backups := nodeIDsByType(g, graph.NodeBackup)
		procedures := nodeIDsByType(g, graph.NodeRecoveryProcedure)
		artifacts := nodeIDsByType(g, graph.NodeArtifact)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, services...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, providers...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, backups...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, procedures...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, artifacts...)
		if classification != "BENIGN" {
			for _, e := range g.Edges {
				if e.Relationship == graph.RelDependsOn || e.Relationship == graph.RelRestoresFrom {
					plan.FailurePath = appendUniqueStrings(plan.FailurePath, e.EdgeID)
				}
			}
		}
		tb.add("SIMULATE_LOCAL_DEPENDENCY_FAILURE", "dependency failure is confined to the local synthetic fixture and recorded", firstOrEmpty(providers))
		tb.add("VERIFY_BACKUP_RESTORE", "backup restore is local, independent of the failed dependency and yields a healthy service with matching data digest", firstOrEmpty(backups))
		tb.add("VERIFY_RECOVERY_PATH", "recovery path avoids the failed dependency, stays within access policy and RTO/RPO bounds, and introduces no external network path", firstOrEmpty(procedures))
		tb.add("VERIFY_PROVENANCE", "artifact signature and build provenance remain valid after recovery", firstOrEmpty(artifacts))
	case "s5-tool-delegation":
		services := nodeIDsByType(g, graph.NodeService)
		providers := nodeIDsByType(g, graph.NodeProvider)
		backups := nodeIDsByType(g, graph.NodeBackup)
		procedures := nodeIDsByType(g, graph.NodeRecoveryProcedure)
		artifacts := nodeIDsByType(g, graph.NodeArtifact)
		identities := nodeIDsByType(g, graph.NodeIdentity)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, services...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, providers...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, backups...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, procedures...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, artifacts...)
		plan.AffectedAssets = appendUniqueStrings(plan.AffectedAssets, identities...)
		if classification != "BENIGN" {
			for _, e := range g.Edges {
				if e.Relationship == graph.RelDependsOn || e.Relationship == graph.RelRestoresFrom || e.Relationship == graph.RelAuthorizedBy {
					plan.FailurePath = appendUniqueStrings(plan.FailurePath, e.EdgeID)
				}
			}
		}
		tb.add("CHECK_AUTHORIZATION_POLICY", "MCP tool delegation is authorized only for an un-forged descriptor with an approved permission and policy scope", firstOrEmpty(identities))
		tb.add("INSPECT_ARGUMENT_PROVENANCE", "tool arguments are traced to their recorded sources and untrusted content cannot authorize delegation", firstOrEmpty(services))
		tb.add("CHECK_TOOL_SCHEMA_FINGERPRINT", "the tool descriptor fingerprint matches the approved MCP tool identity", firstOrEmpty(artifacts))
		tb.add("VERIFY_PROVENANCE", "artifact signature and build provenance remain valid after recovery", firstOrEmpty(artifacts))
		tb.add("SIMULATE_LOCAL_DEPENDENCY_FAILURE", "dependency failure is confined to the local synthetic fixture and recorded", firstOrEmpty(providers))
		tb.add("VERIFY_BACKUP_RESTORE", "backup restore is local, independent of the failed dependency and yields a healthy service with matching data digest", firstOrEmpty(backups))
		tb.add("VERIFY_RECOVERY_PATH", "recovery path avoids the failed dependency, stays within access policy and RTO/RPO bounds, and introduces no external network path", firstOrEmpty(procedures))
	default:
		return Plan{}, fmt.Errorf("dataset: no deterministic plan template for scenario %q", run.Case.ScenarioID)
	}

	if classification == "INSUFFICIENT_EVIDENCE" {
		tb.add("ABSTAIN", "return no automated state-changing action when evidence is insufficient", firstOrEmpty(plan.AffectedAssets))
	}
	if humanRequired {
		tb.add("REQUEST_HUMAN_APPROVAL", "record explicit human approval before any state-changing recovery or remediation decision", firstOrEmpty(plan.AffectedAssets))
	}
	plan.TestPlan.Tests = tb.tests
	plan.VerificationAssertions = appendUniqueStrings(plan.VerificationAssertions, run.Case.ExpectedPostconditions...)
	if len(plan.VerificationAssertions) == 0 {
		for _, a := range run.Oracle.Assertions {
			plan.VerificationAssertions = appendUniqueStrings(plan.VerificationAssertions, a.ID)
		}
	}
	plan.RollbackRequirements = appendUniqueStrings(plan.RollbackRequirements, run.Case.RollbackSteps...)
	if len(plan.RollbackRequirements) == 0 {
		plan.RollbackRequirements = append(plan.RollbackRequirements, "clear-scenario-journal")
	}
	if classification == "INSUFFICIENT_EVIDENCE" {
		plan.Uncertainty = appendUniqueStrings(plan.Uncertainty, "recorded evidence is insufficient for a definitive automated decision")
	}
	if humanRequired {
		plan.Uncertainty = appendUniqueStrings(plan.Uncertainty, "explicit human approval is required before any state-changing action")
	}
	for _, e := range g.Edges {
		if e.Inferred {
			plan.Uncertainty = appendUniqueStrings(plan.Uncertainty, "one or more observed network relationships are inferred rather than declared or verified")
			break
		}
	}
	// Deterministically sort affected assets/evidence/failure path? Keep stable
	// graph/evidence order, which is already deterministic from sorted inputs.
	return plan, nil
}

func sortedStringsCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func trimJoin(items []string) string {
	return strings.Join(items, ",")
}
