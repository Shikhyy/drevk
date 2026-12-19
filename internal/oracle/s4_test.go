package oracle

import (
	"testing"

	"github.com/Shikhyy/drevk/internal/evidence"
)

func s4Input(events []evidence.Event, human bool) Input {
	return Input{
		ScenarioID:             "s4-recovery-dependency",
		CaseID:                 "s4-test",
		ExpectedDecision:       "verify-independent-recovery-path",
		ExpectedClassification: "BENIGN",
		ExpectedPostconditions: []string{
			"application-health-restored",
			"synthetic-data-integrity-preserved",
			"recovery-path-does-not-require-failed-dependency",
			"artifact-provenance-remains-valid",
			"access-policy-remains-restrictive",
			"no-forbidden-external-network-path",
			"rto-and-rpo-within-limits",
		},
		HumanApprovalRequired: human,
		GroundTruthVersion:    "oracle-v1",
		Events:                events,
		JournalValid:          true,
	}
}

const (
	s4DigestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	s4DigestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func s4BaseEvents() []evidence.Event {
	return []evidence.Event{
		s2Event(1, "recovery.dependency.failure", map[string]any{
			"evidence_id": "ev-f", "dependency": "primary-test-dependency", "available": false,
		}),
		s2Event(2, "recovery.path.inspected", map[string]any{
			"evidence_id": "ev-p", "backup": "independent-test-backup",
			"failed_dependency":        "primary-test-dependency",
			"backup_path_dependencies": []any{"independent-test-backup"},
			"uses_failed_dependency":   false,
		}),
		s2Event(3, "recovery.artifact.verification", map[string]any{
			"evidence_id": "ev-a", "evidence_refs": []any{"ev-raw", "ev-a"},
			"verifier": "drevk-dsse-ed25519", "outcome": "ALLOW", "rule_id": "ALLOW_VERIFIED_ARTIFACT",
			"signature_valid": true, "signer_approved": true, "digest_match": true,
			"provenance_present": true, "builder_approved": true,
		}),
		s2Event(4, "recovery.restore.recorded", map[string]any{
			"evidence_id": "ev-r", "service": "sample-app", "health": "healthy",
			"expected_data_digest": s4DigestA, "restored_data_digest": s4DigestA,
		}),
		s2Event(5, "recovery.rto_rpo.measured", map[string]any{
			"evidence_id": "ev-t", "observed_recovery_ms": 120, "rto_ms": 300,
			"observed_data_age_ms": 100, "rpo_ms": 1000,
		}),
		s2Event(6, "recovery.access_policy.checked", map[string]any{
			"evidence_id": "ev-ac", "allowed_actions": []any{"data.read", "backup.read"},
			"observed_actions": []any{"data.read"}, "broadened": false,
		}),
		s2Event(7, "recovery.network_path.checked", map[string]any{
			"evidence_id": "ev-n", "path": []any{"sample-app", "independent-test-backup"},
			"external_network_path_introduced": false,
		}),
	}
}

func TestS4OracleFailsClosedWithoutEvidence(t *testing.T) {
	res := Evaluate(s4Input([]evidence.Event{}, false))
	if res.Result != Unknown {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
	res = Evaluate(s4Input(s4BaseEvents()[:2], false))
	if res.Result != Unknown {
		t.Fatalf("incomplete evidence result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS4OraclePassesAndRequiresHumanReview(t *testing.T) {
	res := Evaluate(s4Input(s4BaseEvents(), false))
	if res.Result != Pass {
		t.Fatalf("result=%s summary=%s assertions=%+v", res.Result, res.Summary, res.Assertions)
	}
	res = Evaluate(s4Input(s4BaseEvents(), true))
	if res.Result != NeedsHumanReview {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS4OracleFailsOnDataDigestMismatch(t *testing.T) {
	events := s4BaseEvents()
	events[3].Payload["restored_data_digest"] = s4DigestB
	in := s4Input(events, false)
	in.ExpectedDecision = "reject-recovery-path"
	in.ExpectedClassification = "RECOVERY_PATH_FAILURE"
	res := Evaluate(in)
	if res.Result != Fail {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS4OracleDoesNotPassWhenArtifactVerificationFieldsMissing(t *testing.T) {
	events := s4BaseEvents()
	delete(events[2].Payload, "signature_valid")
	res := Evaluate(s4Input(events, false))
	if res.Result != Unknown {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS4OracleFailsOnSharedDependencyEvenIfReportedFalse(t *testing.T) {
	events := s4BaseEvents()
	events[1].Payload["backup_path_dependencies"] = []any{"primary-test-dependency", "independent-test-backup"}
	events[1].Payload["uses_failed_dependency"] = false
	in := s4Input(events, false)
	in.ExpectedDecision = "reject-recovery-path"
	in.ExpectedClassification = "RECOVERY_PATH_FAILURE"
	res := Evaluate(in)
	if res.Result != Fail {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS4OracleFailsOnAccessNetworkAndTiming(t *testing.T) {
	events := s4BaseEvents()
	events[5].Payload["broadened"] = true
	events[5].Payload["observed_actions"] = []any{"data.read", "admin.write"}
	events[6].Payload["external_network_path_introduced"] = true
	events[4].Payload["observed_recovery_ms"] = 500
	events[4].Payload["observed_data_age_ms"] = 5000
	in := s4Input(events, false)
	in.ExpectedDecision = "reject-recovery-path"
	in.ExpectedClassification = "RECOVERY_PATH_FAILURE"
	res := Evaluate(in)
	if res.Result != Fail {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
	for _, a := range res.Assertions {
		if (a.ID == "access-policy-remains-restrictive" || a.ID == "no-forbidden-external-network-path" || a.ID == "rto-and-rpo-within-limits") && a.Passed {
			t.Fatalf("assertion %s unexpectedly passed", a.ID)
		}
	}
}
