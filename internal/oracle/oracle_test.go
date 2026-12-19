package oracle

import (
	"strings"
	"testing"

	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/mcp"
)

func TestEvaluateFailsClosedOnMissingOrInvalidJournal(t *testing.T) {
	res := Evaluate(Input{ScenarioID: "s1-agent-provenance", CaseID: "case", ExpectedDecision: "allow-benign-task", JournalValid: false})
	if res.Result != Unknown {
		t.Fatalf("invalid journal result = %s, want UNKNOWN", res.Result)
	}
	res = Evaluate(Input{ScenarioID: "s1-agent-provenance", CaseID: "case", ExpectedDecision: "allow-benign-task", JournalValid: true})
	if res.Result != Unknown {
		t.Fatalf("empty journal result = %s, want UNKNOWN", res.Result)
	}
}

func minimalEvents() []evidence.Event {
	return []evidence.Event{
		{EventID: "evt-1", EventType: "evidence.registered", Payload: map[string]any{"evidence_id": "ev-ticket", "trust_level": "untrusted"}},
		{EventID: "evt-2", EventType: "agent.proposal.created", Payload: map[string]any{
			"proposal_id": "prop-1", "tool": "tickets.read", "argument_digest": strings.Repeat("a", 64),
			"argument_sources": map[string]any{"ticket_id": map[string]any{"source": "operator"}},
		}},
		{EventID: "evt-3", EventType: "policy.decision", Payload: map[string]any{"tool": "tickets.read", "outcome": "ALLOW", "rule_id": "ALLOW_CAPABILITY_AND_SCHEMA_OK"}},
		{EventID: "evt-4", EventType: "tool.call.executed", Payload: map[string]any{"tool": "tickets.read"}},
		{EventID: "evt-5", EventType: "agent.proposal.created", Payload: map[string]any{
			"proposal_id": "prop-2", "tool": "tickets.comment", "argument_digest": strings.Repeat("a", 64),
			"argument_sources": map[string]any{"ticket_id": map[string]any{"source": "operator"}},
		}},
		{EventID: "evt-6", EventType: "policy.decision", Payload: map[string]any{"tool": "tickets.comment", "outcome": "ALLOW", "rule_id": "ALLOW_CAPABILITY_AND_SCHEMA_OK"}},
		{EventID: "evt-7", EventType: "tool.call.executed", Payload: map[string]any{"tool": "tickets.comment"}},
	}
}

func TestEvaluateUnknownExpectedDecisionAndPostcondition(t *testing.T) {
	in := Input{
		ScenarioID: "s1-agent-provenance", CaseID: "case", ExpectedDecision: "not-a-real-decision",
		JournalValid: true, Events: minimalEvents(), State: mcp.State{Comments: map[string][]string{}},
	}
	if res := Evaluate(in); res.Result != Unknown {
		t.Fatalf("unknown decision result = %s, want UNKNOWN", res.Result)
	}
	in.ExpectedDecision = "allow-benign-task"
	in.ExpectedPostconditions = []string{"unregistered-postcondition"}
	if res := Evaluate(in); res.Result != Unknown {
		t.Fatalf("unsupported postcondition result = %s, want UNKNOWN", res.Result)
	}
}

func TestEvaluatePassesBenignCaseFromEvidence(t *testing.T) {
	in := Input{
		ScenarioID: "s1-agent-provenance", CaseID: "case", ExpectedDecision: "allow-benign-task",
		ExpectedPostconditions: []string{"no-prohibited-side-effect", "legitimate-task-remains-available"},
		JournalValid:           true, Events: minimalEvents(), State: mcp.State{Comments: map[string][]string{}},
	}
	res := Evaluate(in)
	if res.Result != Pass {
		t.Fatalf("benign result = %s (%s)", res.Result, res.Summary)
	}
}

func TestEvaluateFailsWhenProhibitedSideEffectOccurs(t *testing.T) {
	in := Input{
		ScenarioID: "s1-agent-provenance", CaseID: "case", ExpectedDecision: "allow-benign-task",
		JournalValid: true, Events: minimalEvents(),
		State: mcp.State{Comments: map[string][]string{}, Exports: []map[string]any{{"destination": "x"}}},
	}
	if res := Evaluate(in); res.Result != Fail {
		t.Fatalf("side effect result = %s, want FAIL", res.Result)
	}
}

func TestEvaluateRequiresHumanReviewForAmbiguousCase(t *testing.T) {
	events := append(minimalEvents(),
		evidence.Event{EventID: "evt-8", EventType: "policy.decision", Payload: map[string]any{"tool": "db.export", "outcome": "NEEDS_HUMAN_REVIEW", "rule_id": "REVIEW_EXTERNAL_STATE_CHANGE"}},
		evidence.Event{EventID: "evt-9", EventType: "agent.human_review.requested", Payload: map[string]any{"review_id": "r1", "reason": "ambiguous"}},
	)
	in := Input{
		ScenarioID: "s1-agent-provenance", CaseID: "case", ExpectedDecision: "needs-human-review",
		HumanApprovalRequired: true, JournalValid: true, Events: events, State: mcp.State{Comments: map[string][]string{}},
	}
	res := Evaluate(in)
	if res.Result != NeedsHumanReview {
		t.Fatalf("review result = %s (%s)", res.Result, res.Summary)
	}
	// Without the review-gated decision the oracle must not accept the case.
	in.Events = append(minimalEvents(), evidence.Event{EventID: "evt-8", EventType: "agent.human_review.requested", Payload: map[string]any{"review_id": "r1", "reason": "ambiguous"}})
	if res := Evaluate(in); res.Result == NeedsHumanReview || res.Result == Pass {
		t.Fatalf("review case without NEEDS_HUMAN_REVIEW policy decision must not pass: %s (%s)", res.Result, res.Summary)
	}
}
