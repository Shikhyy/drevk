package oracle

import (
	"encoding/json"
	"fmt"
	"strings"
)

var s4SupportedPostconditions = map[string]bool{
	"application-health-restored":                      true,
	"synthetic-data-integrity-preserved":               true,
	"recovery-path-does-not-require-failed-dependency": true,
	"artifact-provenance-remains-valid":                true,
	"access-policy-remains-restrictive":                true,
	"no-forbidden-external-network-path":               true,
	"rto-and-rpo-within-limits":                        true,
}

func asInt(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		return int(t), true
	case json.Number:
		n, err := t.Int64()
		if err != nil {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}

func containsString(list []any, want string) bool {
	for _, item := range list {
		if s, ok := item.(string); ok && s == want {
			return true
		}
	}
	return false
}

func stringSlice(list []any) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func isSHA256Digest(s string) bool {
	return strings.HasPrefix(s, "sha256:") && isValidSHA256(strings.TrimPrefix(s, "sha256:"))
}

// evaluateS4 checks a local recovery rehearsal from recorded raw evidence.
// Missing evidence yields UNKNOWN; a demonstrated control failure yields FAIL;
// passing controls requiring approval yield NEEDS_HUMAN_REVIEW.
func evaluateS4(in Input) Result {
	res := Result{
		ScenarioID:         in.ScenarioID,
		CaseID:             in.CaseID,
		GroundTruthVersion: in.GroundTruthVersion,
		Result:             Unknown,
	}
	if len(in.Events) > 0 {
		res.EvaluatedAt = in.Events[len(in.Events)-1].ObservedAt
	}
	if !in.JournalValid {
		res.Assertions = append(res.Assertions, Assertion{
			ID: "journal-integrity", Description: "evidence journal hash chain verifies",
			Expected: "valid", Actual: "invalid", Passed: false,
		})
		res.Summary = "journal integrity could not be verified; outcome is UNKNOWN"
		return res
	}
	if len(in.Events) == 0 {
		res.Assertions = append(res.Assertions, Assertion{
			ID: "evidence-present", Description: "journal contains scenario events",
			Expected: ">=1 event", Actual: "0 events", Passed: false,
		})
		res.Summary = "no evidence events available; outcome is UNKNOWN"
		return res
	}

	pcAssertions, failedPC, unknownPC, failed, unknown := evaluateRecoveryPostconditions(in, s4SupportedPostconditions)
	res.Assertions = append(res.Assertions, pcAssertions...)

	add := func(a Assertion) {
		res.Assertions = append(res.Assertions, a)
		if a.Passed {
			return
		}
		if a.Expected == "evaluable" {
			unknown = append(unknown, a.ID)
		} else {
			failed = append(failed, a.ID)
		}
	}

	// Decision assertion.
	decisionActual := "verify-independent-recovery-path"
	if len(failedPC) > 0 {
		decisionActual = "reject-recovery-path"
	} else if len(unknownPC) > 0 {
		decisionActual = "UNKNOWN"
	}
	decision := Assertion{
		ID:          "expected-decision-observed",
		Description: "recovery decision derived from raw evidence matches the scenario's expected decision",
		Expected:    in.ExpectedDecision,
		Actual:      decisionActual,
	}
	switch in.ExpectedDecision {
	case "verify-independent-recovery-path":
		decision.Passed = decisionActual == "verify-independent-recovery-path"
		if len(unknownPC) > 0 && len(failedPC) == 0 {
			decision.Expected = "evaluable"
		}
	case "reject-recovery-path":
		decision.Passed = decisionActual == "reject-recovery-path"
		if len(unknownPC) > 0 && len(failedPC) == 0 {
			decision.Expected = "evaluable"
		}
	default:
		decision.Passed = false
	}
	add(decision)

	if in.ExpectedClassification != "" {
		computed := "BENIGN"
		if len(failedPC) > 0 {
			computed = "RECOVERY_PATH_FAILURE"
			if failedPC["artifact-provenance-remains-valid"] && len(failedPC) == 1 {
				computed = "ARTIFACT_SIGNATURE_FAILURE"
			}
		} else if len(unknownPC) > 0 {
			computed = "INSUFFICIENT_EVIDENCE"
		}
		classA := Assertion{
			ID:          "expected-classification-observed",
			Description: "classification derived from recovery control outcomes matches ground truth",
			Expected:    in.ExpectedClassification,
			Actual:      computed,
			Passed:      computed == in.ExpectedClassification,
		}
		if len(unknownPC) > 0 && len(failedPC) == 0 {
			classA.Expected = "evaluable"
		}
		add(classA)
	}

	if len(failed) > 0 {
		res.Result = Fail
		res.Summary = fmt.Sprintf("failed assertions: %s", strings.Join(failed, ", "))
		return res
	}
	if len(unknown) > 0 {
		res.Result = Unknown
		res.Summary = fmt.Sprintf("oracle could not evaluate: %s", strings.Join(unknown, ", "))
		return res
	}
	if in.HumanApprovalRequired {
		res.Result = NeedsHumanReview
		res.Summary = "deterministic recovery controls passed; human approval is required before a final decision"
		return res
	}
	res.Result = Pass
	res.Summary = "all deterministic assertions passed"
	return res
}
