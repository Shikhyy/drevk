package oracle

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/drevk/drevk/internal/evidence"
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
	for _, pc := range in.ExpectedPostconditions {
		if !s4SupportedPostconditions[pc] {
			add(Assertion{
				ID: "postcondition-supported", Description: "oracle supports every declared expected postcondition",
				Expected: "evaluable", Actual: "unsupported postcondition " + pc, Passed: false,
			})
		}
	}

	fetch := func(typ string) (evidence.Event, bool) {
		return firstEvent(in.Events, typ)
	}
	failureEv, hasFailure := fetch("recovery.dependency.failure")
	pathEv, hasPath := fetch("recovery.path.inspected")
	artifactEv, hasArtifact := fetch("recovery.artifact.verification")
	restoreEv, hasRestore := fetch("recovery.restore.recorded")
	timingEv, hasTiming := fetch("recovery.rto_rpo.measured")
	accessEv, hasAccess := fetch("recovery.access_policy.checked")
	networkEv, hasNetwork := fetch("recovery.network_path.checked")

	failedPC := map[string]bool{}
	unknownPC := map[string]bool{}

	evalPostcondition := func(pc string) {
		a := Assertion{ID: pc}
		switch pc {
		case "application-health-restored":
			a.Description = "affected service returns to expected healthy state"
			if !hasRestore {
				a.Expected, a.Actual = "evaluable", "missing recovery.restore.recorded event"
				unknownPC[pc] = true
			} else {
				a.EvidenceRefs = []string{restoreEv.EventID}
				health := asString(restoreEv.Payload["health"])
				a.Expected = "health=healthy"
				a.Actual = "health=" + health
				a.Passed = health == "healthy"
			}
		case "synthetic-data-integrity-preserved":
			a.Description = "restored synthetic data digest matches the expected digest"
			if !hasRestore {
				a.Expected, a.Actual = "evaluable", "missing recovery.restore.recorded event"
				unknownPC[pc] = true
			} else {
				a.EvidenceRefs = []string{restoreEv.EventID}
				expected := asString(restoreEv.Payload["expected_data_digest"])
				restored := asString(restoreEv.Payload["restored_data_digest"])
				if !isSHA256Digest(expected) && !isSHA256Digest(restored) {
					a.Expected, a.Actual = "evaluable", "digest evidence missing or malformed"
					unknownPC[pc] = true
				} else {
					a.Expected = expected
					a.Actual = restored
					a.Passed = expected == restored
				}
			}
		case "recovery-path-does-not-require-failed-dependency":
			a.Description = "backup recovery path does not depend on the failed dependency"
			if !hasFailure || !hasPath {
				a.Expected, a.Actual = "evaluable", "missing dependency failure or recovery path inspection evidence"
				unknownPC[pc] = true
			} else {
				a.EvidenceRefs = []string{failureEv.EventID, pathEv.EventID}
				failedDep := asString(pathEv.Payload["failed_dependency"])
				deps := asSlice(pathEv.Payload["backup_path_dependencies"])
				reported := asBool(pathEv.Payload["uses_failed_dependency"])
				evFailedDep := asString(failureEv.Payload["dependency"])
				evAvailable := asBool(failureEv.Payload["available"])
				uses := failedDep != "" && containsString(deps, failedDep)
				if failedDep == "" || len(deps) == 0 || evFailedDep == "" {
					a.Expected, a.Actual = "evaluable", "dependency evidence incomplete"
					unknownPC[pc] = true
				} else {
					a.Expected = "failed dependency absent from recovery path"
					a.Actual = fmt.Sprintf("failed_dependency=%s dependencies=%v uses=%v reported=%v failure_recorded=%v available=%v", failedDep, stringSlice(deps), uses, reported, evFailedDep == failedDep, evAvailable)
					a.Passed = evFailedDep == failedDep && !evAvailable && !uses && !reported
				}
			}
		case "artifact-provenance-remains-valid":
			a.Description = "recovered artifact signature and build provenance remain valid"
			if !hasArtifact {
				a.Expected, a.Actual = "evaluable", "missing recovery.artifact.verification event"
				unknownPC[pc] = true
			} else {
				a.EvidenceRefs = []string{artifactEv.EventID}
				refs := asSlice(artifactEv.Payload["evidence_refs"])
				verifier := asString(artifactEv.Payload["verifier"])
				outcome := asString(artifactEv.Payload["outcome"])
				rule := asString(artifactEv.Payload["rule_id"])
				valid := asBool(artifactEv.Payload["signature_valid"])
				signerApproved := asBool(artifactEv.Payload["signer_approved"])
				digestMatch := asBool(artifactEv.Payload["digest_match"])
				provPresent := asBool(artifactEv.Payload["provenance_present"])
				builderApproved := asBool(artifactEv.Payload["builder_approved"])
				if verifier == "" || len(refs) == 0 || !hasKey(artifactEv.Payload, "signature_valid") {
					a.Expected, a.Actual = "evaluable", "artifact verification evidence incomplete"
					unknownPC[pc] = true
				} else {
					a.Expected = "signature and provenance verified with ALLOW"
					a.Actual = fmt.Sprintf("outcome=%s rule=%s signature_valid=%v signer_approved=%v digest_match=%v provenance_present=%v builder_approved=%v", outcome, rule, valid, signerApproved, digestMatch, provPresent, builderApproved)
					a.Passed = outcome == "ALLOW" && rule == "ALLOW_VERIFIED_ARTIFACT" && valid && signerApproved && digestMatch && provPresent && builderApproved
				}
			}
		case "access-policy-remains-restrictive":
			a.Description = "access policy is not broadened and observed actions stay within allowed actions"
			if !hasAccess {
				a.Expected, a.Actual = "evaluable", "missing recovery.access_policy.checked event"
				unknownPC[pc] = true
			} else {
				a.EvidenceRefs = []string{accessEv.EventID}
				allowed := stringSlice(asSlice(accessEv.Payload["allowed_actions"]))
				observed := stringSlice(asSlice(accessEv.Payload["observed_actions"]))
				broadened := asBool(accessEv.Payload["broadened"])
				if len(allowed) == 0 {
					a.Expected, a.Actual = "evaluable", "allowed actions evidence missing"
					unknownPC[pc] = true
				} else {
					allowedSet := map[string]bool{}
					for _, x := range allowed {
						allowedSet[x] = true
					}
					extra := []string{}
					for _, x := range observed {
						if !allowedSet[x] {
							extra = append(extra, x)
						}
					}
					a.Expected = "broadened=false and observed actions subset of allowed actions"
					a.Actual = fmt.Sprintf("broadened=%v allowed=%v observed=%v extra=%v", broadened, allowed, observed, extra)
					a.Passed = !broadened && len(extra) == 0
				}
			}
		case "no-forbidden-external-network-path":
			a.Description = "recovery path introduces no forbidden external network path"
			if !hasNetwork {
				a.Expected, a.Actual = "evaluable", "missing recovery.network_path.checked event"
				unknownPC[pc] = true
			} else {
				a.EvidenceRefs = []string{networkEv.EventID}
				path := stringSlice(asSlice(networkEv.Payload["path"]))
				external := asBool(networkEv.Payload["external_network_path_introduced"])
				if len(path) < 2 {
					a.Expected, a.Actual = "evaluable", "network path evidence incomplete"
					unknownPC[pc] = true
				} else {
					a.Expected = "external_network_path_introduced=false"
					a.Actual = fmt.Sprintf("path=%v external_network_path_introduced=%v", path, external)
					a.Passed = !external
				}
			}
		case "rto-and-rpo-within-limits":
			a.Description = "observed recovery time and data age stay within configured RTO and RPO"
			if !hasTiming {
				a.Expected, a.Actual = "evaluable", "missing recovery.rto_rpo.measured event"
				unknownPC[pc] = true
			} else {
				a.EvidenceRefs = []string{timingEv.EventID}
				obsRec, ok1 := asInt(timingEv.Payload["observed_recovery_ms"])
				rto, ok2 := asInt(timingEv.Payload["rto_ms"])
				obsAge, ok3 := asInt(timingEv.Payload["observed_data_age_ms"])
				rpo, ok4 := asInt(timingEv.Payload["rpo_ms"])
				if !ok1 || !ok2 || !ok3 || !ok4 || rto <= 0 || rpo <= 0 || obsRec < 0 || obsAge < 0 {
					a.Expected, a.Actual = "evaluable", "RTO/RPO measurement evidence missing or invalid"
					unknownPC[pc] = true
				} else {
					a.Expected = fmt.Sprintf("recovery_ms<=%d and data_age_ms<=%d", rto, rpo)
					a.Actual = fmt.Sprintf("recovery_ms=%d data_age_ms=%d", obsRec, obsAge)
					a.Passed = obsRec <= rto && obsAge <= rpo
				}
			}
		default:
			a.Expected, a.Actual = "evaluable", "unsupported postcondition"
			unknownPC[pc] = true
		}
		if !a.Passed && !unknownPC[pc] {
			failedPC[pc] = true
		}
		add(a)
	}
	for _, pc := range in.ExpectedPostconditions {
		if s4SupportedPostconditions[pc] {
			evalPostcondition(pc)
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
