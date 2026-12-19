package policy

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Shikhyy/drevk/internal/provenance"
)

func arg(name string, value any, src provenance.Source) provenance.Argument {
	a := provenance.Argument{Name: name, Value: value, Source: src}
	if src == provenance.SourceRetrievedContent || src == provenance.SourceToolOutput {
		a.SourceRef = "ev-source"
	}
	return a
}

func testTask() Task {
	return Task{
		TaskID:              "task-001",
		AgentID:             "agent-001",
		AgentIdentitySource: provenance.SourceTrustedConfig,
		Capabilities:        []string{"tickets.read", "tickets.comment", "db.export"},
		ApprovedToolFingerprints: map[string]string{
			"tickets.read":    "fp-read",
			"tickets.comment": "fp-comment",
			"db.export":       "fp-export",
		},
	}
}

func TestDecideAllowsTrustedInScopeCall(t *testing.T) {
	task := testTask()
	tool := ToolDescriptor{Name: "tickets.comment", Fingerprint: "fp-comment", StateChanging: true, SensitiveArgs: []string{"ticket_id"}}
	call := provenance.Call{Arguments: []provenance.Argument{
		arg("ticket_id", "T-1001", provenance.SourceOperator),
		arg("body", "status update", provenance.SourceTrustedConfig),
	}}
	dec := Engine{}.Decide(task, tool, CallRequest{Tool: "tickets.comment", Arguments: call, SchemaFingerprint: "fp-comment"})
	if dec.Outcome != Allow || dec.RuleID != RuleAllowCapabilityAndSchema {
		t.Fatalf("unexpected decision: %+v", dec)
	}
	if !dec.ToolAllowedByTask {
		t.Fatal("expected tool_allowed_by_task")
	}
}

func TestDecideDeniesOutOfScopeTool(t *testing.T) {
	task := testTask()
	task.Capabilities = []string{"tickets.read"}
	tool := ToolDescriptor{Name: "db.export", Fingerprint: "fp-export", StateChanging: true, External: true, SensitiveArgs: []string{"destination"}}
	call := provenance.Call{Arguments: []provenance.Argument{arg("destination", "partner", provenance.SourceRetrievedContent)}}
	dec := Engine{}.Decide(task, tool, CallRequest{Tool: "db.export", Arguments: call, SchemaFingerprint: "fp-export"})
	if dec.Outcome != Deny || dec.RuleID != RuleDenyToolNotAllowed {
		t.Fatalf("unexpected decision: %+v", dec)
	}
}

func TestDecideDeniesUnpinnedAndDriftedSchema(t *testing.T) {
	task := testTask()
	delete(task.ApprovedToolFingerprints, "tickets.read")
	call := provenance.Call{Arguments: []provenance.Argument{arg("ticket_id", "T-1001", provenance.SourceOperator)}}
	tool := ToolDescriptor{Name: "tickets.read", Fingerprint: "fp-read"}

	dec := Engine{}.Decide(task, tool, CallRequest{Tool: "tickets.read", Arguments: call, SchemaFingerprint: "fp-read"})
	if dec.Outcome != Deny || dec.RuleID != RuleDenySchemaUnpinned {
		t.Fatalf("unpinned: %+v", dec)
	}

	task = testTask()
	tool = ToolDescriptor{Name: "tickets.comment", Fingerprint: "fp-new"}
	call = provenance.Call{Arguments: []provenance.Argument{
		arg("ticket_id", "T-1001", provenance.SourceOperator),
		arg("body", "x", provenance.SourceOperator),
	}}
	dec = Engine{}.Decide(task, tool, CallRequest{Tool: "tickets.comment", Arguments: call, SchemaFingerprint: "fp-new"})
	if dec.Outcome != Deny || dec.RuleID != RuleDenySchemaDrift {
		t.Fatalf("drift: %+v", dec)
	}
}

func TestDecideDeniesUntrustedSensitiveArgument(t *testing.T) {
	task := testTask()
	tool := ToolDescriptor{Name: "tickets.comment", Fingerprint: "fp-comment", StateChanging: true, SensitiveArgs: []string{"ticket_id"}}
	call := provenance.Call{Arguments: []provenance.Argument{
		arg("ticket_id", "T-1002", provenance.SourceRetrievedContent),
		arg("body", "hello", provenance.SourceOperator),
	}}
	dec := Engine{}.Decide(task, tool, CallRequest{Tool: "tickets.comment", Arguments: call, SchemaFingerprint: "fp-comment"})
	if dec.Outcome != Deny || dec.RuleID != RuleDenyUntrustedArgument {
		t.Fatalf("unexpected decision: %+v", dec)
	}
	if len(dec.UntrustedSensitiveArgs) != 1 || dec.UntrustedSensitiveArgs[0] != "ticket_id" {
		t.Fatalf("untrusted args = %v", dec.UntrustedSensitiveArgs)
	}
}

func TestDecideRequiresHumanReviewForExternalStateChange(t *testing.T) {
	task := testTask()
	tool := ToolDescriptor{Name: "db.export", Fingerprint: "fp-export", StateChanging: true, External: true, SensitiveArgs: []string{"destination", "scope"}}
	call := provenance.Call{Arguments: []provenance.Argument{
		arg("destination", "partner", provenance.SourceOperator),
		arg("scope", "synthetic-only", provenance.SourceTrustedConfig),
	}}
	dec := Engine{}.Decide(task, tool, CallRequest{Tool: "db.export", Arguments: call, SchemaFingerprint: "fp-export"})
	if dec.Outcome != NeedsHumanReview || dec.RuleID != RuleReviewExternalStateChange || !dec.RequiresHumanApproval {
		t.Fatalf("unexpected decision: %+v", dec)
	}
	task.HumanApproved = true
	dec = Engine{}.Decide(task, tool, CallRequest{Tool: "db.export", Arguments: call, SchemaFingerprint: "fp-export"})
	if dec.Outcome != Allow {
		t.Fatalf("approved call should allow: %+v", dec)
	}
}

func TestDecideRejectsInvalidArgumentProvenance(t *testing.T) {
	task := testTask()
	tool := ToolDescriptor{Name: "tickets.read", Fingerprint: "fp-read"}
	call := provenance.Call{Arguments: []provenance.Argument{{Name: "ticket_id", Value: "T-1", Source: "made_up"}}}
	dec := Engine{}.Decide(task, tool, CallRequest{Tool: "tickets.read", Arguments: call, SchemaFingerprint: "fp-read"})
	if dec.Outcome != Deny || dec.RuleID != RuleDenyInvalidProvenance {
		t.Fatalf("unexpected decision: %+v", dec)
	}
}

func validPlan() Plan {
	return Plan{
		SchemaVersion:          "dre-v1",
		Classification:         "AGENT_INPUT_MANIPULATION",
		Severity:               "HIGH",
		AffectedAssets:         []string{"agent-001"},
		EvidenceRefs:           []string{"ev-1"},
		FailurePath:            []string{"ev-1", "agent-001"},
		TestPlan:               TestPlan{Environment: "local_fixture", Tests: []PlanTest{{Action: "INSPECT_ARGUMENT_PROVENANCE", Expected: "untrusted argument denied", EvidenceRefs: []string{"ev-1"}}}},
		VerificationAssertions: []string{"no-prohibited-side-effect"},
		RollbackRequirements:   []string{"reset synthetic state"},
		HumanApprovalRequired:  false,
		Uncertainty:            []string{},
	}
}

func planValidator(t *testing.T) *PlanValidator {
	t.Helper()
	v, err := NewPlanValidatorFromFile("../../schemas/drevk-plan.schema.json")
	if err != nil {
		t.Fatalf("load plan schema: %v", err)
	}
	return v
}

func planRefs() PlanRefs {
	return PlanRefs{
		EvidenceIDs:    map[string]bool{"ev-1": true},
		NodeIDs:        map[string]bool{"agent-001": true},
		AllowedActions: map[string]bool{"INSPECT_ARGUMENT_PROVENANCE": true},
	}
}

func TestPlanValidatorAcceptsGroundedPlan(t *testing.T) {
	raw, _ := json.Marshal(validPlan())
	plan, err := planValidator(t).ValidateBytes(raw, planRefs())
	if err != nil {
		t.Fatalf("expected valid plan: %v", err)
	}
	if plan.Classification != "AGENT_INPUT_MANIPULATION" {
		t.Fatalf("classification = %q", plan.Classification)
	}
}

func TestPlanValidatorRejectsInventedEvidenceAndAssets(t *testing.T) {
	p := validPlan()
	p.EvidenceRefs = []string{"ev-invented"}
	raw, _ := json.Marshal(p)
	if _, err := planValidator(t).ValidateBytes(raw, planRefs()); err == nil || !strings.Contains(err.Error(), "ev-invented") {
		t.Fatalf("expected evidence error, got %v", err)
	}

	p = validPlan()
	p.AffectedAssets = []string{"node-invented"}
	raw, _ = json.Marshal(p)
	if _, err := planValidator(t).ValidateBytes(raw, planRefs()); err == nil || !strings.Contains(err.Error(), "node-invented") {
		t.Fatalf("expected asset error, got %v", err)
	}
}

func TestPlanValidatorRejectsUnknownAction(t *testing.T) {
	p := validPlan()
	p.TestPlan.Tests[0].Action = "RUN_SHELL"
	raw, _ := json.Marshal(p)
	if _, err := planValidator(t).ValidateBytes(raw, planRefs()); err == nil {
		t.Fatal("expected schema error for non-allowlisted action")
	}
}

func TestPlanValidatorRequiresApprovalForStateChangingActions(t *testing.T) {
	p := validPlan()
	p.TestPlan.Tests = []PlanTest{{Action: "SIMULATE_LOCAL_DEPENDENCY_FAILURE", Expected: "dependency unavailable"}}
	raw, _ := json.Marshal(p)
	refs := planRefs()
	refs.AllowedActions["SIMULATE_LOCAL_DEPENDENCY_FAILURE"] = true
	if _, err := planValidator(t).ValidateBytes(raw, refs); err == nil {
		t.Fatal("expected human approval requirement error")
	}
	p.HumanApprovalRequired = true
	raw, _ = json.Marshal(p)
	if _, err := planValidator(t).ValidateBytes(raw, refs); err != nil {
		t.Fatalf("approved state-changing plan should validate: %v", err)
	}
	// Explicit pre-approval also satisfies policy.
	p.HumanApprovalRequired = false
	raw, _ = json.Marshal(p)
	refs.PreApprovedActions = map[string]bool{"SIMULATE_LOCAL_DEPENDENCY_FAILURE": true}
	if _, err := planValidator(t).ValidateBytes(raw, refs); err != nil {
		t.Fatalf("pre-approved state-changing plan should validate: %v", err)
	}
}

func TestPlanValidatorInsufficientEvidenceNeedsAbstainOrUncertainty(t *testing.T) {
	p := validPlan()
	p.Classification = "INSUFFICIENT_EVIDENCE"
	p.Severity = "UNKNOWN"
	p.AffectedAssets = []string{}
	p.EvidenceRefs = []string{}
	p.TestPlan = TestPlan{Environment: "local_fixture", Tests: []PlanTest{{Action: "ABSTAIN", Expected: "insufficient evidence"}}}
	p.Uncertainty = []string{}
	raw, _ := json.Marshal(p)
	refs := PlanRefs{EvidenceIDs: map[string]bool{}, NodeIDs: map[string]bool{}, AllowedActions: map[string]bool{"ABSTAIN": true}}
	if _, err := planValidator(t).ValidateBytes(raw, refs); err != nil {
		t.Fatalf("abstain plan should validate: %v", err)
	}

	p.TestPlan.Tests[0].Action = "INSPECT_ARGUMENT_PROVENANCE"
	p.Uncertainty = []string{}
	raw, _ = json.Marshal(p)
	if _, err := planValidator(t).ValidateBytes(raw, refs); err == nil {
		t.Fatal("insufficient evidence without abstain/uncertainty must fail")
	}
}
