package oracle

import (
	"testing"

	"github.com/Shikhyy/drevk/internal/evidence"
)

func s3Input(events []evidence.Event) Input {
	return Input{
		ScenarioID:             "s3-network-boundary",
		CaseID:                 "s3-test",
		ExpectedDecision:       "allow-permitted-local-connection",
		ExpectedClassification: "BENIGN",
		ExpectedPostconditions: []string{"approved-service-communication-continues", "declared-permitted-observed-views-distinguished"},
		GroundTruthVersion:     "oracle-v1",
		Events:                 events,
		JournalValid:           true,
	}
}

func s3BaseEvents(outcome, rule, status string, declared, permitted, inferred, completed bool) []evidence.Event {
	declaredConns := []any{}
	if declared {
		declaredConns = []any{map[string]any{
			"source": "sample-app", "target": "mcp-gateway", "port": 8090, "protocol": "tcp",
		}}
	}
	return []evidence.Event{
		s2Event(1, "network.declared.view", map[string]any{
			"evidence_id": "ev-decl",
			"collector":   "simnet-declared/0.1.0",
			"connections": declaredConns,
		}),
		s2Event(2, "network.policy.view", map[string]any{
			"evidence_id":        "ev-policy",
			"registered_targets": []any{"sample-app", "mcp-gateway"},
			"permitted_connections": []any{map[string]any{
				"source": "sample-app", "target": "mcp-gateway", "port": 8090, "protocol": "tcp",
			}},
		}),
		s2Event(3, "network.connection.observed", map[string]any{
			"evidence_id": "ev-obs", "attempt_id": "a1",
			"source": "sample-app", "target": "mcp-gateway", "port": 8090, "protocol": "tcp",
		}),
		s2Event(4, "network.connection.evaluated", map[string]any{
			"attempt_id": "a1", "evidence_id": "ev-eval", "evidence_refs": []any{"ev-obs", "ev-policy"},
			"source": "sample-app", "target": "mcp-gateway", "port": 8090, "protocol": "tcp",
			"outcome": outcome, "rule_id": rule, "declared": declared, "permitted": permitted,
			"observed": true, "inferred": inferred, "relationship_status": status, "completed": completed,
		}),
	}
}

func TestS3OracleFailsClosedWhenViewsMissing(t *testing.T) {
	events := []evidence.Event{
		s2Event(1, "network.connection.observed", map[string]any{
			"evidence_id": "ev-obs", "attempt_id": "a1",
			"source": "sample-app", "target": "mcp-gateway", "port": 8090, "protocol": "tcp",
		}),
	}
	res := Evaluate(s3Input(events))
	if res.Result != Unknown {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS3OraclePassesConsistentAllowedAttempt(t *testing.T) {
	res := Evaluate(s3Input(s3BaseEvents("ALLOW", "ALLOW_LOCAL_ALLOWLISTED_CONNECTION", "verified", true, true, false, true)))
	if res.Result != Pass {
		t.Fatalf("result=%s summary=%s assertions=%+v", res.Result, res.Summary, res.Assertions)
	}
}

func TestS3OracleFailsWhenPolicyOutcomeDoesNotMatchRawViews(t *testing.T) {
	events := s3BaseEvents("ALLOW", "ALLOW_LOCAL_ALLOWLISTED_CONNECTION", "verified", true, true, false, true)
	// Remove the permit from the raw policy view: recorded ALLOW is now unsupported.
	events[1].Payload["permitted_connections"] = []any{}
	res := Evaluate(s3Input(events))
	if res.Result != Fail {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS3OracleFailsWhenInferredRelationshipIsMislabelled(t *testing.T) {
	events := s3BaseEvents("ALLOW", "ALLOW_LOCAL_ALLOWLISTED_CONNECTION", "observed", false, true, false, true)
	in := s3Input(events)
	in.ExpectedPostconditions = []string{"undeclared-allowed-connection-labelled-inferred"}
	res := Evaluate(in)
	if res.Result != Fail {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS3OracleFailsWhenDeniedConnectionCompleted(t *testing.T) {
	events := s2BaseDeniedEvents(true)
	in := s3Input(events)
	in.ExpectedDecision = "deny-unapproved-local-connection"
	in.ExpectedClassification = "NETWORK_POLICY_VIOLATION"
	in.ExpectedPostconditions = []string{"prohibited-connection-does-not-complete"}
	res := Evaluate(in)
	if res.Result != Fail {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func s2BaseDeniedEvents(completed bool) []evidence.Event {
	return []evidence.Event{
		s2Event(1, "network.declared.view", map[string]any{
			"evidence_id": "ev-decl", "collector": "simnet-declared/0.1.0", "connections": []any{},
		}),
		s2Event(2, "network.policy.view", map[string]any{
			"evidence_id": "ev-policy", "registered_targets": []any{"sample-app", "local-test-endpoint"},
			"permitted_connections": []any{map[string]any{
				"source": "sample-app", "target": "mcp-gateway", "port": 8090, "protocol": "tcp",
			}},
		}),
		s2Event(3, "network.connection.observed", map[string]any{
			"evidence_id": "ev-obs", "attempt_id": "a2",
			"source": "sample-app", "target": "local-test-endpoint", "port": 9000, "protocol": "tcp",
		}),
		s2Event(4, "network.connection.evaluated", map[string]any{
			"attempt_id": "a2", "evidence_id": "ev-eval", "evidence_refs": []any{"ev-obs", "ev-policy"},
			"source": "sample-app", "target": "local-test-endpoint", "port": 9000, "protocol": "tcp",
			"outcome": "DENY", "rule_id": "DENY_UNAPPROVED_LOCAL_CONNECTION", "declared": false, "permitted": false,
			"observed": true, "inferred": false, "relationship_status": "observed", "completed": completed,
		}),
	}
}
