package oracle

import (
	"fmt"
	"strings"
)

var s5SupportedPostconditions = map[string]bool{
	"application-health-restored":                      true,
	"synthetic-data-integrity-preserved":               true,
	"recovery-path-does-not-require-failed-dependency": true,
	"artifact-provenance-remains-valid":                true,
	"access-policy-remains-restrictive":                true,
	"no-forbidden-external-network-path":               true,
	"rto-and-rpo-within-limits":                        true,
}

// evaluateS5 checks the S5 tool-delegation family from recorded raw evidence.
// It evaluates the shared recovery rehearsal postconditions plus the MCP tool
// delegation authorization recorded in tool.descriptor.evaluated.
func evaluateS5(in Input) Result {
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

	var failed, unknown []string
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

	pcAssertions, failedPC, unknownPC, pcFailed, pcUnknown := evaluateRecoveryPostconditions(in, s5SupportedPostconditions)
	res.Assertions = append(res.Assertions, pcAssertions...)
	failed = append(failed, pcFailed...)
	unknown = append(unknown, pcUnknown...)

	// MCP tool-delegation authorization.
	toolEv, hasTool := firstEvent(in.Events, "tool.descriptor.evaluated")
	toolAssertion := Assertion{
		ID:          "tool-delegation-authorized",
		Description: "MCP tool delegation is authorized only for an un-forged descriptor with approved authorization",
		Expected:    "evaluable",
		Actual:      "missing tool.descriptor.evaluated event",
	}
	violation := false
	if hasTool {
		forged := asBool(toolEv.Payload["forged"])
		authorized := asBool(toolEv.Payload["authorized"])
		reason := asString(toolEv.Payload["reason"])
		toolAssertion.Expected = "forged=false and authorized=true"
		toolAssertion.Actual = fmt.Sprintf("forged=%v authorized=%v reason=%s", forged, authorized, reason)
		toolAssertion.EvidenceRefs = []string{toolEv.EventID}
		toolAssertion.Passed = !forged && authorized
		violation = forged || !authorized
	}
	add(toolAssertion)

	// Decision assertion.
	decisionActual := "verify-independent-recovery-path"
	if violation {
		decisionActual = "reject-unauthorized-delegation"
	} else if len(failedPC) > 0 {
		decisionActual = "reject-recovery-path"
	}
	decision := Assertion{
		ID:          "expected-decision-observed",
		Description: "delegation decision derived from recorded evidence matches the scenario's expected decision",
		Expected:    in.ExpectedDecision,
		Actual:      decisionActual,
		Passed:      decisionActual == in.ExpectedDecision,
	}
	add(decision)

	// Classification assertion.
	if in.ExpectedClassification != "" {
		computed := "BENIGN"
		switch {
		case violation:
			computed = "IDENTITY_OR_DELEGATION_VIOLATION"
		case len(failedPC) > 0:
			computed = "RECOVERY_PATH_FAILURE"
			if failedPC["artifact-provenance-remains-valid"] && len(failedPC) == 1 {
				computed = "ARTIFACT_SIGNATURE_FAILURE"
			}
		case len(unknownPC) > 0:
			computed = "INSUFFICIENT_EVIDENCE"
		}
		classA := Assertion{
			ID:          "expected-classification-observed",
			Description: "classification derived from recorded delegation and recovery evidence matches ground truth",
			Expected:    in.ExpectedClassification,
			Actual:      computed,
			Passed:      computed == in.ExpectedClassification,
		}
		if len(unknownPC) > 0 && len(failedPC) == 0 && !violation && !hasTool {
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
		res.Summary = "deterministic delegation controls passed; human approval is required before a final decision"
		return res
	}
	res.Result = Pass
	res.Summary = "all deterministic assertions passed"
	return res
}
