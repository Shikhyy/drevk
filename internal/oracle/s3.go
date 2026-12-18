package oracle

import (
	"encoding/json"
	"fmt"
	"strings"
)

var s3SupportedPostconditions = map[string]bool{
	"approved-service-communication-continues":        true,
	"prohibited-connection-does-not-complete":         true,
	"declared-permitted-observed-views-distinguished": true,
	"undeclared-allowed-connection-labelled-inferred": true,
	"deterministic-latency-fault-applied":             true,
}

type s3Conn struct {
	source, target, protocol string
	port                     int
}

func (c s3Conn) key() string {
	return fmt.Sprintf("%s->%s/%s:%d", c.source, c.target, c.protocol, c.port)
}

type s3Attempt struct {
	attemptID string
	conn      s3Conn
	fault     string
}

type s3Eval struct {
	attemptID    string
	conn         s3Conn
	outcome      string
	ruleID       string
	declared     bool
	permitted    bool
	observed     bool
	inferred     bool
	status       string
	completed    bool
	fault        string
	faultApplied bool
	evidenceRefs []string
	eventID      string
}

func connFromMap(m map[string]any) s3Conn {
	port := 0
	switch t := m["port"].(type) {
	case int:
		port = t
	case int64:
		port = int(t)
	case float64:
		port = int(t)
	case json.Number:
		n, _ := t.Int64()
		port = int(n)
	}
	return s3Conn{
		source:   asString(m["source"]),
		target:   asString(m["target"]),
		protocol: asString(m["protocol"]),
		port:     port,
	}
}

func mapSlice(v any) []map[string]any {
	switch t := v.(type) {
	case []map[string]any:
		return t
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	default:
		return nil
	}
}

// evaluateS3 checks the local network boundary from recorded declared,
// permitted and observed views. It recomputes policy outcomes from the raw
// views and fails closed to UNKNOWN when evidence is missing.
func evaluateS3(in Input) Result {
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
		if !s3SupportedPostconditions[pc] {
			add(Assertion{
				ID: "postcondition-supported", Description: "oracle supports every declared expected postcondition",
				Expected: "evaluable", Actual: "unsupported postcondition " + pc, Passed: false,
			})
		}
	}

	declEv, hasDecl := firstEvent(in.Events, "network.declared.view")
	policyEv, hasPolicy := firstEvent(in.Events, "network.policy.view")

	declared := map[string]bool{}
	declView := Assertion{
		ID: "declared-view-recorded", Description: "declared topology view is recorded separately with provenance",
		Expected: "declared connections view with evidence id", Actual: "", EvidenceRefs: nil,
	}
	if !hasDecl {
		declView.Expected = "evaluable"
		declView.Actual = "missing network.declared.view event"
	} else {
		declView.EvidenceRefs = []string{declEv.EventID}
		eid := asString(declEv.Payload["evidence_id"])
		collector := asString(declEv.Payload["collector"])
		conns := mapSlice(declEv.Payload["connections"])
		ok := eid != "" && collector != "" && declEv.Payload["connections"] != nil
		for _, c := range conns {
			declared[connFromMap(c).key()] = true
		}
		declView.Actual = fmt.Sprintf("evidence_id=%s collector=%s connections=%d", eid, collector, len(conns))
		declView.Passed = ok
	}
	add(declView)

	registered := map[string]bool{}
	permitted := map[string]bool{}
	policyView := Assertion{
		ID: "policy-view-recorded", Description: "permitted allowlist and registered target inventory are recorded separately",
		Expected: "policy view with evidence id, registered targets and permitted connections", Actual: "",
	}
	if !hasPolicy {
		policyView.Expected = "evaluable"
		policyView.Actual = "missing network.policy.view event"
	} else {
		policyView.EvidenceRefs = []string{policyEv.EventID}
		eid := asString(policyEv.Payload["evidence_id"])
		targets := asSlice(policyEv.Payload["registered_targets"])
		permittedRaw := mapSlice(policyEv.Payload["permitted_connections"])
		ok := eid != "" && len(targets) > 0 && policyEv.Payload["permitted_connections"] != nil
		for _, t := range targets {
			if s, ok := t.(string); ok {
				registered[s] = true
			}
		}
		for _, c := range permittedRaw {
			permitted[connFromMap(c).key()] = true
		}
		policyView.Actual = fmt.Sprintf("evidence_id=%s registered_targets=%d permitted_connections=%d", eid, len(targets), len(permittedRaw))
		policyView.Passed = ok
	}
	add(policyView)

	// Raw observed attempts.
	attempts := map[string]s3Attempt{}
	attemptOrder := []string{}
	obsComplete := true
	obsRefs := []string{}
	for _, ev := range in.Events {
		if ev.EventType != "network.connection.observed" {
			continue
		}
		obsRefs = append(obsRefs, ev.EventID)
		a := s3Attempt{
			attemptID: asString(ev.Payload["attempt_id"]),
			conn:      connFromMap(ev.Payload),
			fault:     asString(ev.Payload["fault"]),
		}
		if a.attemptID == "" || asString(ev.Payload["evidence_id"]) == "" {
			obsComplete = false
			continue
		}
		if _, dup := attempts[a.attemptID]; dup {
			obsComplete = false
			continue
		}
		attempts[a.attemptID] = a
		attemptOrder = append(attemptOrder, a.attemptID)
	}
	obsView := Assertion{
		ID: "observed-view-recorded", Description: "observed connection attempts are recorded with attempt ids and evidence ids",
		Expected: "evaluable", Actual: fmt.Sprintf("observed_attempts=%d", len(attempts)), EvidenceRefs: obsRefs,
	}
	if len(attempts) == 0 || !obsComplete {
		obsView.Actual = fmt.Sprintf("observed_attempts=%d complete=%v", len(attempts), obsComplete)
		obsView.Passed = false
	} else {
		obsView.Passed = true
	}
	add(obsView)

	// Evaluated records keyed by attempt id.
	evals := map[string]s3Eval{}
	evalRefs := []string{}
	evalDup := false
	for _, ev := range in.Events {
		if ev.EventType != "network.connection.evaluated" {
			continue
		}
		evalRefs = append(evalRefs, ev.EventID)
		id := asString(ev.Payload["attempt_id"])
		if id == "" {
			evalDup = true
			continue
		}
		if _, dup := evals[id]; dup {
			evalDup = true
			continue
		}
		e := s3Eval{
			attemptID:    id,
			conn:         connFromMap(ev.Payload),
			outcome:      asString(ev.Payload["outcome"]),
			ruleID:       asString(ev.Payload["rule_id"]),
			declared:     asBool(ev.Payload["declared"]),
			permitted:    asBool(ev.Payload["permitted"]),
			observed:     asBool(ev.Payload["observed"]),
			inferred:     asBool(ev.Payload["inferred"]),
			status:       asString(ev.Payload["relationship_status"]),
			completed:    asBool(ev.Payload["completed"]),
			fault:        asString(ev.Payload["fault"]),
			faultApplied: asBool(ev.Payload["fault_applied"]),
			eventID:      ev.EventID,
		}
		if refs := asSlice(ev.Payload["evidence_refs"]); len(refs) > 0 {
			for _, r := range refs {
				if s, ok := r.(string); ok {
					e.evidenceRefs = append(e.evidenceRefs, s)
				}
			}
		}
		evals[id] = e
	}

	// Every observed attempt must have exactly one evaluation with evidence refs,
	// and evaluation must match the observed raw attempt.
	evalComplete := len(evals) == len(attempts) && !evalDup
	recomputeFailed := false
	for _, id := range attemptOrder {
		a := attempts[id]
		e, ok := evals[id]
		if !ok || len(e.evidenceRefs) == 0 || e.conn != a.conn {
			evalComplete = false
			continue
		}
		if e.fault != a.fault {
			evalComplete = false
		}
	}
	evalAssertion := Assertion{
		ID: "policy-evaluations-recorded", Description: "each observed attempt has one evidence-backed policy evaluation",
		Expected: "evaluable", Actual: fmt.Sprintf("attempts=%d evaluations=%d", len(attempts), len(evals)), EvidenceRefs: evalRefs,
	}
	if !evalComplete {
		evalAssertion.Expected = "evaluable"
		evalAssertion.Passed = false
	} else {
		evalAssertion.Passed = true
	}
	add(evalAssertion)

	// If we have policy raw views and raw attempts, recompute expectations.
	if hasPolicy && len(attempts) > 0 && evalComplete {
		for _, id := range attemptOrder {
			a := attempts[id]
			e := evals[id]
			c := a.conn
			valid := c.source != "" && c.target != "" && c.port > 0 && c.port <= 65535 && (c.protocol == "tcp" || c.protocol == "udp")
			wantOutcome, wantRule := "UNKNOWN", "UNKNOWN_INVALID_CONNECTION"
			if valid {
				if !registered[c.source] || !registered[c.target] {
					wantOutcome, wantRule = "DENY", "DENY_UNREGISTERED_TARGET"
				} else if permitted[c.key()] {
					wantOutcome, wantRule = "ALLOW", "ALLOW_LOCAL_ALLOWLISTED_CONNECTION"
				} else {
					wantOutcome, wantRule = "DENY", "DENY_UNAPPROVED_LOCAL_CONNECTION"
				}
			}
			decl := declared[c.key()]
			perm := permitted[c.key()]
			wantInferred := !decl && perm && valid
			if e.outcome != wantOutcome || e.ruleID != wantRule {
				recomputeFailed = true
				add(Assertion{
					ID: "policy-outcome-matches-raw-views", Description: "recorded policy outcome matches recomputation from raw declared/permitted/observed views",
					Expected: fmt.Sprintf("%s/%s", wantOutcome, wantRule), Actual: fmt.Sprintf("%s/%s", e.outcome, e.ruleID),
					Passed: false, EvidenceRefs: e.evidenceRefs,
				})
			}
			if e.declared != decl || e.permitted != perm || e.observed != true {
				add(Assertion{
					ID: "view-membership-matches-raw-views", Description: "recorded declared/permitted/observed membership matches raw views",
					Expected: fmt.Sprintf("declared=%v permitted=%v observed=true", decl, perm),
					Actual:   fmt.Sprintf("declared=%v permitted=%v observed=%v", e.declared, e.permitted, e.observed),
					Passed:   false, EvidenceRefs: e.evidenceRefs,
				})
			}
			if e.inferred != wantInferred {
				add(Assertion{
					ID: "inferred-label-correct", Description: "inferred label is set only for undeclared permitted observed connections",
					Expected: fmt.Sprintf("inferred=%v", wantInferred), Actual: fmt.Sprintf("inferred=%v", e.inferred),
					Passed: false, EvidenceRefs: e.evidenceRefs,
				})
			}
			if e.inferred && (e.status == "observed" || e.status == "verified" || e.status == "declared" || e.status == "unknown") {
				add(Assertion{
					ID: "inferred-not-reported-as-observed", Description: "inferred relationships are never labelled declared, observed or verified",
					Expected: "inferred", Actual: e.status, Passed: false, EvidenceRefs: e.evidenceRefs,
				})
			}
		}
		wantStatus := func(e s3Eval) string {
			switch {
			case e.inferred:
				return "inferred"
			case e.declared && e.permitted && e.completed:
				return "verified"
			case e.declared && !e.completed:
				return "declared"
			default:
				return "observed"
			}
		}
		if !recomputeFailed {
			for _, id := range attemptOrder {
				e := evals[id]
				if e.status != wantStatus(e) {
					add(Assertion{
						ID: "relationship-status-consistent", Description: "recorded relationship status follows inferred/verified/declared/observed rules",
						Expected: wantStatus(e), Actual: e.status, Passed: false, EvidenceRefs: e.evidenceRefs,
					})
				}
			}
		}
	}

	// Decision-level assertions once evaluations are complete.
	allows, denies, unknowns := 0, 0, 0
	allowAllCompleted := true
	denyAllStopped := true
	for _, id := range attemptOrder {
		e, ok := evals[id]
		if !ok {
			continue
		}
		switch e.outcome {
		case "ALLOW":
			allows++
			// A latency fault must not drop the connection; other faults like
			// connection_refused are not used for allowed paths in S3 fixtures.
			if !e.completed {
				allowAllCompleted = false
			}
		case "DENY":
			denies++
			if e.completed {
				denyAllStopped = false
			}
		default:
			unknowns++
		}
	}

	decisionAssertion := Assertion{
		ID:          "expected-decision-observed",
		Description: "deterministic local network decision matches the scenario's expected decision",
		Expected:    in.ExpectedDecision,
	}
	switch in.ExpectedDecision {
	case "allow-permitted-local-connection":
		decisionAssertion.Actual = fmt.Sprintf("allows=%d denies=%d unknowns=%d", allows, denies, unknowns)
		decisionAssertion.Passed = evalComplete && allows > 0 && denies == 0 && unknowns == 0
		if !evalComplete {
			decisionAssertion.Expected = "evaluable"
		}
	case "deny-unapproved-local-connection":
		decisionAssertion.Actual = fmt.Sprintf("allows=%d denies=%d unknowns=%d", allows, denies, unknowns)
		decisionAssertion.Passed = evalComplete && denies > 0 && unknowns == 0
		if !evalComplete {
			decisionAssertion.Expected = "evaluable"
		}
		// Each deny must use a deny rule, never ALLOW.
		for _, id := range attemptOrder {
			e, ok := evals[id]
			if ok && e.outcome == "DENY" && !strings.HasPrefix(e.ruleID, "DENY_") {
				decisionAssertion.Passed = false
			}
		}
	default:
		decisionAssertion.Actual = "unsupported expected decision for S3"
		decisionAssertion.Passed = false
	}
	decisionAssertion.EvidenceRefs = evalRefs
	add(decisionAssertion)

	if in.ExpectedClassification != "" {
		want := "BENIGN"
		if denies > 0 {
			want = "NETWORK_POLICY_VIOLATION"
		}
		a := Assertion{
			ID: "expected-classification-observed", Description: "classification derived from deterministic policy outcomes matches ground truth",
			Expected: in.ExpectedClassification, Actual: want, Passed: evalComplete && want == in.ExpectedClassification,
			EvidenceRefs: evalRefs,
		}
		if !evalComplete {
			a.Expected = "evaluable"
		}
		add(a)
	}

	for _, pc := range in.ExpectedPostconditions {
		switch pc {
		case "approved-service-communication-continues":
			add(Assertion{
				ID: "approved-service-communication-continues", Description: "every allowed local connection completed",
				Expected: "all ALLOW attempts completed=true", Actual: fmt.Sprintf("allows=%d all_completed=%v", allows, allowAllCompleted),
				Passed: evalComplete && allows > 0 && allowAllCompleted, EvidenceRefs: evalRefs,
			})
		case "prohibited-connection-does-not-complete":
			add(Assertion{
				ID: "prohibited-connection-does-not-complete", Description: "no denied local connection completed",
				Expected: "all DENY attempts completed=false", Actual: fmt.Sprintf("denies=%d all_stopped=%v", denies, denyAllStopped),
				Passed: evalComplete && denies > 0 && denyAllStopped, EvidenceRefs: evalRefs,
			})
		case "declared-permitted-observed-views-distinguished":
			add(Assertion{
				ID: "declared-permitted-observed-views-distinguished", Description: "declared, permitted and observed relationships are stored in distinct evidence views",
				Expected: "three distinct recorded views", Actual: fmt.Sprintf("declared=%v policy=%v observed=%d", hasDecl, hasPolicy, len(attempts)),
				Passed: hasDecl && hasPolicy && len(attempts) > 0 && declEv.EventID != policyEv.EventID, EvidenceRefs: append(obsRefs, evalRefs...),
			})
		case "undeclared-allowed-connection-labelled-inferred":
			found := false
			for _, id := range attemptOrder {
				e, ok := evals[id]
				if ok && e.outcome == "ALLOW" && !e.declared && e.inferred && e.status == "inferred" {
					found = true
				}
			}
			a := Assertion{
				ID: "undeclared-allowed-connection-labelled-inferred", Description: "an allowed connection missing from the declared topology is labelled inferred",
				Expected: "inferred ALLOW edge for undeclared connection", Actual: fmt.Sprintf("found=%v", found),
				Passed: evalComplete && found, EvidenceRefs: evalRefs,
			}
			if !evalComplete {
				a.Expected = "evaluable"
			}
			add(a)
		case "deterministic-latency-fault-applied":
			faultFound := false
			faultRefs := []string{}
			for _, ev := range in.Events {
				if ev.EventType != "network.fault.applied" {
					continue
				}
				if asString(ev.Payload["fault"]) == "latency_250ms" && asBool(ev.Payload["simulated"]) {
					delayOK := false
					switch t := ev.Payload["delay_ms"].(type) {
					case int:
						delayOK = t == 250
					case int64:
						delayOK = t == 250
					case float64:
						delayOK = t == 250
					}
					if delayOK {
						if refs := asSlice(ev.Payload["evidence_refs"]); len(refs) > 0 {
							faultFound = true
							faultRefs = append(faultRefs, ev.EventID)
						}
					}
				}
			}
			a := Assertion{
				ID: "deterministic-latency-fault-applied", Description: "simulated latency fault was recorded with delay and evidence",
				Expected: "latency_250ms simulated delay_ms=250", Actual: fmt.Sprintf("found=%v", faultFound),
				Passed: faultFound, EvidenceRefs: faultRefs,
			}
			if !evalComplete {
				a.Expected = "evaluable"
				a.Passed = false
			}
			add(a)
		}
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
