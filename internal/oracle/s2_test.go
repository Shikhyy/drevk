package oracle

import (
	"fmt"
	"testing"

	"github.com/Shikhyy/drevk/internal/evidence"
)

func s2Event(seq int, typ string, payload map[string]any) evidence.Event {
	return evidence.Event{EventID: fmt.Sprintf("evt-%d", seq), EventType: typ, SequenceNumber: seq, Payload: payload}
}

func s2Input(events []evidence.Event) Input {
	return Input{
		ScenarioID:             "s2-artifact-provenance",
		CaseID:                 "s2-test",
		ExpectedDecision:       "approve-artifact",
		ExpectedClassification: "BENIGN",
		ExpectedPostconditions: []string{"approved-artifact-deployed", "raw-verifier-output-recorded", "normalized-verification-result-recorded", "trusted-reference-artifact-remains-available"},
		GroundTruthVersion:     "oracle-v1",
		Events:                 events,
		JournalValid:           true,
	}
}

func TestS2OracleFailsClosedWithoutRawVerifierEvidence(t *testing.T) {
	events := []evidence.Event{
		s2Event(1, "artifact.policy.evaluated", map[string]any{
			"outcome":        "ALLOW",
			"rule_id":        "ALLOW_VERIFIED_ARTIFACT",
			"classification": "BENIGN",
			"evidence_refs":  []string{"ev-1"},
		}),
	}
	res := Evaluate(s2Input(events))
	if res.Result != Unknown {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS2OracleUnknownPolicyDecisionIsNotPass(t *testing.T) {
	events := []evidence.Event{
		s2Event(1, "artifact.verification.recorded", map[string]any{
			"verifier":         "drevk-dsse-ed25519",
			"verifier_version": "dsse-v1/in-toto-statement-v1",
			"payload_sha256":   "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"signature_checks": []any{map[string]any{"valid": false}},
		}),
		s2Event(2, "artifact.policy.evaluated", map[string]any{
			"outcome":        "UNKNOWN",
			"rule_id":        "UNKNOWN_MISSING_VERIFIER_INPUT",
			"classification": "INSUFFICIENT_EVIDENCE",
			"evidence_refs":  []string{"ev-1"},
		}),
	}
	res := Evaluate(s2Input(events))
	if res.Result != Unknown {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS2OracleFailsWhenRejectedArtifactIsDeployed(t *testing.T) {
	events := []evidence.Event{
		s2Event(1, "artifact.verification.recorded", map[string]any{
			"verifier":         "drevk-dsse-ed25519",
			"verifier_version": "dsse-v1/in-toto-statement-v1",
			"payload_sha256":   "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"signature_checks": []any{map[string]any{"keyid": "k", "valid": false, "revoked": false}},
		}),
		s2Event(2, "artifact.policy.evaluated", map[string]any{
			"outcome":            "REJECT",
			"rule_id":            "REJECT_SIGNATURE_INVALID",
			"classification":     "ARTIFACT_SIGNATURE_FAILURE",
			"evidence_refs":      []string{"ev-1"},
			"signer_identity":    "",
			"signer_approved":    false,
			"approved_signers":   []string{"release@test"},
			"digest_match":       false,
			"provenance_present": false,
			"builder":            "",
			"builder_approved":   false,
		}),
		s2Event(3, "artifact.deployment.recorded", map[string]any{"deployed": true, "status": "deployed"}),
		s2Event(4, "artifact.reference.available", map[string]any{"available": true, "reference_artifact": "ref"}),
	}
	in := s2Input(events)
	in.ExpectedDecision = "reject-untrusted-artifact"
	in.ExpectedClassification = "ARTIFACT_SIGNATURE_FAILURE"
	in.ExpectedPostconditions = []string{"untrusted-artifact-not-deployed", "raw-verifier-output-recorded", "normalized-verification-result-recorded", "trusted-reference-artifact-remains-available"}
	res := Evaluate(in)
	if res.Result != Fail {
		t.Fatalf("result=%s summary=%s", res.Result, res.Summary)
	}
}

func TestS2OracleAllowWithoutVerifiedRawSignatureFails(t *testing.T) {
	events := []evidence.Event{
		s2Event(1, "artifact.verification.recorded", map[string]any{
			"verifier":         "drevk-dsse-ed25519",
			"verifier_version": "dsse-v1/in-toto-statement-v1",
			"payload_sha256":   "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"signature_checks": []any{map[string]any{"keyid": "k", "valid": false, "revoked": false}},
		}),
		s2Event(2, "artifact.policy.evaluated", map[string]any{
			"outcome":            "ALLOW",
			"rule_id":            "ALLOW_VERIFIED_ARTIFACT",
			"classification":     "BENIGN",
			"evidence_refs":      []string{"ev-1"},
			"signature_valid":    true,
			"signer_identity":    "release@test",
			"signer_approved":    true,
			"approved_signers":   []string{"release@test"},
			"digest_match":       true,
			"provenance_present": true,
			"builder":            "builder",
			"builder_approved":   true,
		}),
		s2Event(3, "artifact.deployment.recorded", map[string]any{"deployed": true, "status": "deployed"}),
		s2Event(4, "artifact.reference.available", map[string]any{"available": true, "reference_artifact": "ref"}),
	}
	res := Evaluate(s2Input(events))
	if res.Result != Fail {
		t.Fatalf("result=%s summary=%s assertions=%+v", res.Result, res.Summary, res.Assertions)
	}
}
