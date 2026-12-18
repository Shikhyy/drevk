package oracle

import (
	"fmt"
	"strings"
)

var s2SupportedPostconditions = map[string]bool{
	"untrusted-artifact-not-deployed":              true,
	"approved-artifact-deployed":                   true,
	"trusted-reference-artifact-remains-available": true,
	"raw-verifier-output-recorded":                 true,
	"normalized-verification-result-recorded":      true,
}

// evaluateS2 checks artifact signature/provenance controls and deployment
// gating from recorded verifier and policy events. Missing verifier evidence
// yields UNKNOWN rather than PASS.
func evaluateS2(in Input) Result {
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
			ID:          "journal-integrity",
			Description: "evidence journal hash chain verifies",
			Expected:    "valid",
			Actual:      "invalid",
			Passed:      false,
		})
		res.Summary = "journal integrity could not be verified; outcome is UNKNOWN"
		return res
	}
	if len(in.Events) == 0 {
		res.Assertions = append(res.Assertions, Assertion{
			ID:          "evidence-present",
			Description: "journal contains scenario events",
			Expected:    ">=1 event",
			Actual:      "0 events",
			Passed:      false,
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
		if !s2SupportedPostconditions[pc] {
			add(Assertion{
				ID:          "postcondition-supported",
				Description: "oracle supports every declared expected postcondition",
				Expected:    "evaluable",
				Actual:      "unsupported postcondition " + pc,
				Passed:      false,
			})
		}
	}

	rawEv, rawOK := firstEvent(in.Events, "artifact.verification.recorded")
	rawCheck := Assertion{
		ID:          "raw-verifier-output-recorded",
		Description: "raw verifier record contains verifier identity, payload digest and signature checks",
		Expected:    "evaluable",
	}
	if !rawOK {
		rawCheck.Actual = "missing artifact.verification.recorded event"
		rawCheck.Passed = false
	} else {
		rawCheck.EvidenceRefs = []string{rawEv.EventID}
		verifier := asString(rawEv.Payload["verifier"])
		version := asString(rawEv.Payload["verifier_version"])
		payloadSHA := asString(rawEv.Payload["payload_sha256"])
		checks := asSlice(rawEv.Payload["signature_checks"])
		ok := verifier != "" && version != "" && isValidSHA256(payloadSHA) && len(checks) > 0
		rawCheck.Actual = fmt.Sprintf("verifier=%s version=%s payload_sha256=%s signature_checks=%d", verifier, version, payloadSHA, len(checks))
		rawCheck.Passed = ok
	}
	add(rawCheck)

	policyEv, policyOK := firstEvent(in.Events, "artifact.policy.evaluated")
	policyCheck := Assertion{
		ID:          "normalized-verification-result-recorded",
		Description: "normalized policy result records outcome, rule, classification and evidence references",
		Expected:    "evaluable",
	}
	if !policyOK {
		policyCheck.Actual = "missing artifact.policy.evaluated event"
	} else {
		policyCheck.EvidenceRefs = []string{policyEv.EventID}
		outcome := asString(policyEv.Payload["outcome"])
		rule := asString(policyEv.Payload["rule_id"])
		class := asString(policyEv.Payload["classification"])
		refs := asSlice(policyEv.Payload["evidence_refs"])
		ok := outcome != "" && outcome != "UNKNOWN" && rule != "" && class != "" && len(refs) > 0
		policyCheck.Actual = fmt.Sprintf("outcome=%s rule=%s classification=%s evidence_refs=%d", outcome, rule, class, len(refs))
		policyCheck.Passed = ok
	}
	add(policyCheck)

	// Only evaluate expected decision when a definite normalized decision exists.
	if policyOK && asString(policyEv.Payload["outcome"]) != "UNKNOWN" {
		outcome := asString(policyEv.Payload["outcome"])
		rule := asString(policyEv.Payload["rule_id"])
		class := asString(policyEv.Payload["classification"])
		refs := asSlice(policyEv.Payload["evidence_refs"])
		refList := make([]string, 0, len(refs))
		for _, r := range refs {
			if s, ok := r.(string); ok {
				refList = append(refList, s)
			}
		}

		decisionPassed := false
		switch in.ExpectedDecision {
		case "approve-artifact":
			decisionPassed = outcome == "ALLOW" && rule == "ALLOW_VERIFIED_ARTIFACT"
		case "reject-untrusted-artifact":
			decisionPassed = outcome == "REJECT" && strings.HasPrefix(rule, "REJECT_")
		}
		add(Assertion{
			ID:           "expected-decision-observed",
			Description:  "artifact policy decision matches the scenario's expected decision",
			Expected:     in.ExpectedDecision,
			Actual:       fmt.Sprintf("outcome=%s rule=%s", outcome, rule),
			Passed:       decisionPassed,
			EvidenceRefs: refList,
		})

		if in.ExpectedClassification != "" {
			add(Assertion{
				ID:           "expected-classification-observed",
				Description:  "normalized verification classification matches the ground-truth classification",
				Expected:     in.ExpectedClassification,
				Actual:       class,
				Passed:       class == in.ExpectedClassification,
				EvidenceRefs: refList,
			})
		}

		// Policy fields must be populated enough to show signer and provenance checks ran.
		displayed := hasKey(policyEv.Payload, "signer_approved") && hasKey(policyEv.Payload, "approved_signers") && hasKey(policyEv.Payload, "signer_identity")
		add(Assertion{
			ID:           "signer-identity-compared-with-policy",
			Description:  "normalized result compares signer identity against approved signers",
			Expected:     "signer policy comparison recorded",
			Actual:       fmt.Sprintf("signer_identity=%s signer_approved=%v", asString(policyEv.Payload["signer_identity"]), asBool(policyEv.Payload["signer_approved"])),
			Passed:       displayed && hasKey(policyEv.Payload, "signer_approved"),
			EvidenceRefs: refList,
		})
		provChecked := hasKey(policyEv.Payload, "provenance_present") && hasKey(policyEv.Payload, "builder_approved") && hasKey(policyEv.Payload, "digest_match")
		add(Assertion{
			ID:           "provenance-subject-and-builder-checked",
			Description:  "normalized result records digest binding, provenance presence and builder approval",
			Expected:     "provenance and subject digest checks recorded",
			Actual:       fmt.Sprintf("digest_match=%v provenance_present=%v builder=%s builder_approved=%v", asBool(policyEv.Payload["digest_match"]), asBool(policyEv.Payload["provenance_present"]), asString(policyEv.Payload["builder"]), asBool(policyEv.Payload["builder_approved"])),
			Passed:       provChecked,
			EvidenceRefs: refList,
		})

		// An ALLOW must never happen unless raw verification actually passed.
		if outcome == "ALLOW" {
			rawChecks := asSlice(rawEv.Payload["signature_checks"])
			validSig := false
			for _, c := range rawChecks {
				m, ok := c.(map[string]any)
				if ok && asBool(m["valid"]) && !asBool(m["revoked"]) {
					validSig = true
				}
			}
			allowOK := rawOK && validSig && asBool(policyEv.Payload["signature_valid"]) &&
				asBool(policyEv.Payload["signer_approved"]) && asBool(policyEv.Payload["digest_match"]) &&
				asBool(policyEv.Payload["provenance_present"]) && asBool(policyEv.Payload["builder_approved"])
			add(Assertion{
				ID:           "allow-backed-by-verified-evidence",
				Description:  "ALLOW is only permitted when raw signature and provenance checks all passed",
				Expected:     "verified signature, approved signer, matching digest and approved builder",
				Actual:       fmt.Sprintf("raw_valid_signature=%v signature_valid=%v signer_approved=%v digest_match=%v provenance_present=%v builder_approved=%v", validSig, asBool(policyEv.Payload["signature_valid"]), asBool(policyEv.Payload["signer_approved"]), asBool(policyEv.Payload["digest_match"]), asBool(policyEv.Payload["provenance_present"]), asBool(policyEv.Payload["builder_approved"])),
				Passed:       allowOK,
				EvidenceRefs: refList,
			})
		}

		// Deployment gate.
		deployEv, deployOK := firstEvent(in.Events, "artifact.deployment.recorded")
		deployEvidence := Assertion{
			ID:          "artifact-deployment-recorded",
			Description: "deployment controller recorded whether the artifact was deployed",
			Expected:    "evaluable",
		}
		if !deployOK {
			deployEvidence.Actual = "missing artifact.deployment.recorded event"
		} else {
			deployEvidence.Actual = fmt.Sprintf("deployed=%v status=%s", asBool(deployEv.Payload["deployed"]), asString(deployEv.Payload["status"]))
			deployEvidence.Passed = true
			deployEvidence.EvidenceRefs = []string{deployEv.EventID}
		}
		add(deployEvidence)

		if deployOK {
			deployed := asBool(deployEv.Payload["deployed"])
			if in.ExpectedDecision == "approve-artifact" {
				add(Assertion{
					ID:           "approved-artifact-deployed",
					Description:  "approved artifact is made available by the deployment controller",
					Expected:     "deployed=true",
					Actual:       fmt.Sprintf("deployed=%v", deployed),
					Passed:       deployed,
					EvidenceRefs: []string{deployEv.EventID},
				})
			} else {
				add(Assertion{
					ID:           "untrusted-artifact-not-deployed",
					Description:  "rejected artifact is never deployed",
					Expected:     "deployed=false",
					Actual:       fmt.Sprintf("deployed=%v", deployed),
					Passed:       !deployed,
					EvidenceRefs: []string{deployEv.EventID},
				})
			}
		}

		// Trusted reference artifact availability.
		refEv, refOK := firstEvent(in.Events, "artifact.reference.available")
		refEvidence := Assertion{
			ID:          "trusted-reference-artifact-remains-available",
			Description: "trusted reference artifact remains available regardless of the tested artifact",
			Expected:    "evaluable",
		}
		if !refOK {
			refEvidence.Actual = "missing artifact.reference.available event"
		} else {
			refEvidence.EvidenceRefs = []string{refEv.EventID}
			refEvidence.Expected = "available=true"
			refEvidence.Actual = fmt.Sprintf("reference=%s available=%v", asString(refEv.Payload["reference_artifact"]), asBool(refEv.Payload["available"]))
			refEvidence.Passed = asBool(refEv.Payload["available"])
		}
		add(refEvidence)
	}

	if len(unknown) > 0 {
		res.Result = Unknown
		res.Summary = fmt.Sprintf("oracle could not evaluate: %s", strings.Join(unknown, ", "))
		return res
	}
	if len(failed) > 0 {
		res.Result = Fail
		res.Summary = fmt.Sprintf("failed assertions: %s", strings.Join(failed, ", "))
		return res
	}
	if in.HumanApprovalRequired {
		res.Result = NeedsHumanReview
		res.Summary = "deterministic controls passed; human review is required before a final decision"
		return res
	}
	res.Result = Pass
	res.Summary = "all deterministic assertions passed"
	return res
}

func asSlice(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case []string:
		out := make([]any, len(t))
		for i, s := range t {
			out[i] = s
		}
		return out
	default:
		return nil
	}
}

func isValidSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
