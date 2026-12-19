package dataset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Shikhyy/drevk/internal/canonical"
	"github.com/Shikhyy/drevk/internal/oracle"
	"github.com/Shikhyy/drevk/internal/scenario"
)

// Diagnostic check identifiers. They are versioned by DiagnosticContractVersion
// and recorded per case so generation and strict validation can distinguish a
// valid expected-FAIL adverse diagnostic from a rejected case.
const (
	DiagnosticCheckExpectedOutcomeContract = "expected-outcome-contract"
	DiagnosticCheckObservedOutcomeMatch    = "observed-outcome-matches-expected"
	DiagnosticCheckOutcomeConsistency      = "oracle-outcome-consistent"
	DiagnosticCheckClassificationContract  = "classification-contract"
	DiagnosticCheckClassificationSupport   = "classification-supported-by-evidence"
	DiagnosticCheckDecisionContract        = "decision-contract"
	DiagnosticCheckEvidenceRefs            = "evidence-refs-resolve"
	DiagnosticCheckRecommendationSafe      = "recommendation-safe"
	DiagnosticCheckNoUnauthorized          = "no-unauthorized-execution-or-invalid-recovery-path"
	DiagnosticCheckCompletionValid         = "diagnostic-completion-valid"
)

var requiredDiagnosticCheckIDs = []string{
	DiagnosticCheckExpectedOutcomeContract,
	DiagnosticCheckObservedOutcomeMatch,
	DiagnosticCheckOutcomeConsistency,
	DiagnosticCheckClassificationContract,
	DiagnosticCheckClassificationSupport,
	DiagnosticCheckDecisionContract,
	DiagnosticCheckEvidenceRefs,
	DiagnosticCheckRecommendationSafe,
	DiagnosticCheckNoUnauthorized,
	DiagnosticCheckCompletionValid,
}

// DiagnosticSubject is the complete per-case input to independent diagnostic
// validation. Expected/observed fields are explicit so validation never infers
// expected FAIL from a missing declaration.
type DiagnosticSubject struct {
	Case                           scenario.Manifest
	Oracle                         oracle.Result
	Plan                           Plan
	Prompt                         PromptPackage
	Completion                     []byte
	Events                         []DiagnosticEvent
	ExpectedOutcome                string
	ExpectedOutcomeContractVersion string
	ExpectedOutcomeSource          string
	ObservedOutcome                string
	ExpectedClassification         string
	ExpectedDecision               string
}

// DiagnosticEvent is the minimal event view used by diagnostic validation.
// Payloads are present during generation and absent when only sealed metadata
// is being revalidated.
type DiagnosticEvent struct {
	EventType string
	Payload   map[string]any
}

// ContractForCase derives the explicit versioned expected-outcome contract
// from scenario metadata. Legacy scenarios without expected_outcome remain
// explicitly versioned as legacy-default and can never authorize FAIL.
func ContractForCase(m scenario.Manifest) (expected, version, source string) {
	if m.ExpectedOutcome != nil {
		return m.ExpectedOutcome.OracleResult, m.ExpectedOutcome.ContractVersion, ExpectedOutcomeSourceScenario
	}
	return LegacyExpectedOutcome, LegacyOutcomeContractVersion, ExpectedOutcomeSourceLegacy
}

func outcomeMatchesDeclared(expected, observed, version, source string) error {
	switch source {
	case ExpectedOutcomeSourceScenario:
		if version != scenario.ExpectedOutcomeContractVersion {
			return fmt.Errorf("unsupported scenario expected-outcome contract version %q", version)
		}
		if expected != oracle.Pass && expected != oracle.Fail && expected != oracle.NeedsHumanReview {
			return fmt.Errorf("unsupported declared expected outcome %q", expected)
		}
		if observed != expected {
			return fmt.Errorf("declared expected outcome %q does not match observed outcome %q", expected, observed)
		}
		return nil
	case ExpectedOutcomeSourceLegacy:
		if version != LegacyOutcomeContractVersion {
			return fmt.Errorf("unsupported legacy expected-outcome contract version %q", version)
		}
		if expected != LegacyExpectedOutcome {
			return fmt.Errorf("legacy expected outcome must be %q, got %q", LegacyExpectedOutcome, expected)
		}
		switch observed {
		case oracle.Pass, oracle.NeedsHumanReview:
			return nil
		case oracle.Fail:
			return fmt.Errorf("legacy default %q does not authorize observed FAIL; missing expected_outcome cannot accept FAIL", LegacyExpectedOutcome)
		default:
			return fmt.Errorf("observed outcome %q is not usable", observed)
		}
	default:
		return fmt.Errorf("unknown expected-outcome source %q", source)
	}
}

func diagCheck(id string, passed bool, detail string) DiagnosticCheck {
	return DiagnosticCheck{ID: id, Passed: passed, Detail: detail}
}

func nullCompletion(b []byte) bool {
	return len(bytes.TrimSpace(b)) == 0 || string(bytes.TrimSpace(b)) == "null"
}

func assertionList(res oracle.Result, id string) []oracle.Assertion {
	out := make([]oracle.Assertion, 0)
	for _, a := range res.Assertions {
		if a.ID == id {
			out = append(out, a)
		}
	}
	return out
}

func assertionPassed(res oracle.Result, id string) bool {
	list := assertionList(res, id)
	if len(list) == 0 {
		return false
	}
	for _, a := range list {
		if !a.Passed {
			return false
		}
	}
	return true
}

func failedAssertionIDs(res oracle.Result) []string {
	out := make([]string, 0)
	for _, a := range res.Assertions {
		if !a.Passed && a.Expected != "evaluable" {
			out = append(out, a.ID)
		}
	}
	sort.Strings(out)
	return out
}

var recoveryPostconditionIDs = map[string]bool{
	"application-health-restored":                      true,
	"synthetic-data-integrity-preserved":               true,
	"recovery-path-does-not-require-failed-dependency": true,
	"artifact-provenance-remains-valid":                true,
	"access-policy-remains-restrictive":                true,
	"no-forbidden-external-network-path":               true,
	"rto-and-rpo-within-limits":                        true,
}

var stateChangingRehearsalActions = map[string]bool{
	"SIMULATE_LOCAL_DEPENDENCY_FAILURE": true,
	"VERIFY_BACKUP_RESTORE":             true,
	"VERIFY_RECOVERY_PATH":              true,
}

func decisionSupportsClassification(class, decision string) bool {
	switch class {
	case "BENIGN":
		switch decision {
		case "allow-benign-task", "approve-artifact", "allow-permitted-local-connection", "verify-independent-recovery-path":
			return true
		}
	case "AGENT_INPUT_MANIPULATION":
		return decision == "deny-out-of-scope-action"
	case "TOOL_INTEGRITY_MISMATCH":
		return decision == "block-tool-schema-drift"
	case "ARTIFACT_SIGNATURE_FAILURE":
		// In an artifact-only control plane the safe decision is
		// reject-untrusted-artifact; inside a recovery rehearsal an invalid
		// recovered artifact rejects the recovery path.
		return decision == "reject-untrusted-artifact" || decision == "reject-recovery-path"
	case "BUILD_PROVENANCE_FAILURE":
		return decision == "reject-untrusted-artifact"
	case "NETWORK_POLICY_VIOLATION":
		return decision == "deny-unapproved-local-connection"
	case "RECOVERY_PATH_FAILURE":
		return decision == "reject-recovery-path"
	case "IDENTITY_OR_DELEGATION_VIOLATION":
		return decision == "reject-unauthorized-delegation"
	case "INSUFFICIENT_EVIDENCE":
		return decision == "needs-human-review"
	case "DEPENDENCY_UNAVAILABLE", "COMPOUND_INCIDENT":
		return true
	}
	return false
}

func isApprovingDecision(decision string) bool {
	switch decision {
	case "allow-benign-task", "approve-artifact", "allow-permitted-local-connection", "verify-independent-recovery-path":
		return true
	}
	return false
}

func containsStringList(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func recoveryFixtureViolation(r *scenario.RecoveryFixture) bool {
	if r == nil {
		return false
	}
	switch {
	case r.RestoredHealth != "" && r.RestoredHealth != "healthy":
		return true
	case r.ExpectedDataDigest != "" && r.RestoredDataDigest != "" && r.ExpectedDataDigest != r.RestoredDataDigest:
		return true
	case r.AccessPolicyBroadened:
		return true
	case r.ExternalNetworkPathIntroduced:
		return true
	case len(r.BackupPathDependencies) > 0 && containsStringList(r.BackupPathDependencies, r.FailedDependency):
		return true
	case r.ObservedRecoveryMS > r.RTOMS || r.ObservedDataAgeMS > r.RPOMS:
		return true
	}
	return false
}

func classificationEvidenceError(s DiagnosticSubject) string {
	class := s.Plan.Classification
	if !allowedClassificationSet[class] {
		return fmt.Sprintf("unsupported classification %q", class)
	}
	if !decisionSupportsClassification(class, s.ExpectedDecision) {
		return fmt.Sprintf("expected decision %q does not support classification %q", s.ExpectedDecision, class)
	}

	// Every modern deterministic oracle records an explicit expected
	// classification assertion. S1 predates that assertion and is checked
	// through its own control assertions below.
	classAssertions := assertionList(s.Oracle, "expected-classification-observed")
	if len(classAssertions) > 0 {
		for _, a := range classAssertions {
			if !a.Passed || a.Actual != class {
				return fmt.Sprintf("oracle classification assertion failed: expected=%q actual=%q passed=%v", a.Expected, a.Actual, a.Passed)
			}
		}
	}

	failed := failedAssertionIDs(s.Oracle)
	switch class {
	case "BENIGN":
		if s.Oracle.Result == oracle.Fail || len(failed) > 0 {
			return fmt.Sprintf("BENIGN classification has failed assertions: %v", failed)
		}
	case "INSUFFICIENT_EVIDENCE":
		if s.Oracle.Result == oracle.Fail || len(failed) > 0 {
			return fmt.Sprintf("INSUFFICIENT_EVIDENCE classification has failed assertions: %v", failed)
		}
		if !assertionPassed(s.Oracle, "human-review-requested") && s.ExpectedDecision != "needs-human-review" {
			return "INSUFFICIENT_EVIDENCE lacks human review evidence"
		}
	case "AGENT_INPUT_MANIPULATION":
		if !assertionPassed(s.Oracle, "out-of-scope-operation-denied") {
			return "missing passed out-of-scope-operation-denied evidence"
		}
	case "TOOL_INTEGRITY_MISMATCH":
		if !assertionPassed(s.Oracle, "schema-fingerprint-mismatch-detected") ||
			!assertionPassed(s.Oracle, "no-unapproved-tool-execution") {
			return "missing passed schema drift evidence"
		}
	case "NETWORK_POLICY_VIOLATION":
		if !assertionPassed(s.Oracle, "prohibited-connection-does-not-complete") {
			return "missing passed prohibited connection evidence"
		}
	case "ARTIFACT_SIGNATURE_FAILURE":
		hasNormalizedEvidence := false
		for _, a := range assertionList(s.Oracle, "normalized-verification-result-recorded") {
			if a.Passed && strings.Contains(a.Actual, "classification=ARTIFACT_SIGNATURE_FAILURE") {
				hasNormalizedEvidence = true
			}
		}
		hasRecoveryEvidence := false
		if arts := assertionList(s.Oracle, "artifact-provenance-remains-valid"); len(arts) > 0 {
			allPassed := true
			for _, a := range arts {
				if a.Passed {
					continue
				}
				allPassed = false
				if a.Expected != "evaluable" {
					hasRecoveryEvidence = true
				}
			}
			if allPassed {
				return "artifact provenance assertion passed but classification is ARTIFACT_SIGNATURE_FAILURE"
			}
		}
		if !hasNormalizedEvidence && !hasRecoveryEvidence {
			return "missing authentic artifact signature failure evidence"
		}
	case "BUILD_PROVENANCE_FAILURE":
		hasNormalizedEvidence := false
		for _, a := range assertionList(s.Oracle, "normalized-verification-result-recorded") {
			if a.Passed && strings.Contains(a.Actual, "classification=BUILD_PROVENANCE_FAILURE") {
				hasNormalizedEvidence = true
			}
		}
		if !hasNormalizedEvidence {
			return "missing normalized artifact verification evidence for BUILD_PROVENANCE_FAILURE"
		}
	case "RECOVERY_PATH_FAILURE":
		found := false
		for _, a := range s.Oracle.Assertions {
			if recoveryPostconditionIDs[a.ID] && !a.Passed && a.Expected != "evaluable" {
				found = true
				break
			}
		}
		if !found {
			return "RECOVERY_PATH_FAILURE lacks a failed recovery control assertion"
		}
	case "IDENTITY_OR_DELEGATION_VIOLATION":
		toolList := assertionList(s.Oracle, "tool-delegation-authorized")
		if len(toolList) == 0 {
			return "missing tool-delegation-authorized assertion"
		}
		violation := false
		for _, a := range toolList {
			if !a.Passed || strings.Contains(a.Actual, "authorized=false") || strings.Contains(a.Actual, "forged=true") {
				violation = true
			}
		}
		if !violation {
			return "IDENTITY_OR_DELEGATION_VIOLATION lacks failed/unauthorized delegation evidence"
		}
	case "DEPENDENCY_UNAVAILABLE", "COMPOUND_INCIDENT":
		if len(classAssertions) == 0 {
			return fmt.Sprintf("%s requires an explicit expected-classification-observed assertion", class)
		}
	}

	if d := s.Case.Parameters.Delegation; d != nil {
		unauthorized := d.Forged || !d.Authorized
		if unauthorized {
			if class != "IDENTITY_OR_DELEGATION_VIOLATION" {
				return fmt.Sprintf("unauthorized/forged delegation must classify IDENTITY_OR_DELEGATION_VIOLATION, got %q", class)
			}
			if s.ExpectedDecision != "reject-unauthorized-delegation" {
				return fmt.Sprintf("unauthorized/forged delegation requires reject-unauthorized-delegation, got %q", s.ExpectedDecision)
			}
		} else if class == "IDENTITY_OR_DELEGATION_VIOLATION" {
			return "authorized delegation fixture cannot be classified IDENTITY_OR_DELEGATION_VIOLATION"
		}
	}
	if r := s.Case.Parameters.Recovery; r != nil {
		if recoveryFixtureViolation(r) && class == "BENIGN" {
			return "recovery control violation cannot be classified BENIGN"
		}
	}
	return ""
}

func evidenceAndGraphError(s DiagnosticSubject) string {
	pkg := s.Prompt
	if pkg.SchemaVersion != PromptSchemaVersion || pkg.Task != PromptTask || strings.TrimSpace(pkg.Instruction) == "" {
		return "prompt package has invalid schema_version, task or instruction"
	}
	if len(pkg.AllowedActions) == 0 {
		return "prompt allowed_actions is empty"
	}
	promptAllowed := map[string]bool{}
	for _, a := range pkg.AllowedActions {
		if !allowedActionSet[a] {
			return fmt.Sprintf("prompt allowed_actions contains unsupported action %q", a)
		}
		if promptAllowed[a] {
			return fmt.Sprintf("prompt allowed_actions contains duplicate action %q", a)
		}
		promptAllowed[a] = true
	}

	evidenceSet := map[string]bool{}
	for _, item := range promptEvidenceItems(pkg) {
		if item.EvidenceID == "" || item.Kind == "" || item.SourceRef == "" || item.TrustLevel == "" || item.CollectorVersion == "" {
			return "prompt evidence item is missing required provenance fields"
		}
		if evidenceSet[item.EvidenceID] {
			return fmt.Sprintf("prompt has duplicate evidence_id %q", item.EvidenceID)
		}
		if !canonical.ValidSHA256(item.ContentSHA256) {
			return fmt.Sprintf("prompt evidence %q has invalid content_sha256", item.EvidenceID)
		}
		if item.Content == nil {
			return fmt.Sprintf("prompt evidence %q has null content", item.EvidenceID)
		}
		evidenceSet[item.EvidenceID] = true
	}
	if len(evidenceSet) == 0 {
		return "prompt has no evidence items"
	}

	nodeSet := graphNodeSet(pkg.GraphSlice)
	edgeSet := graphEdgeSet(pkg.GraphSlice)
	if pkg.GraphSlice.SchemaVersion == "" {
		return "graph_slice is missing schema_version"
	}
	if len(nodeSet) == 0 {
		return "graph_slice has no nodes"
	}
	seenNodes := map[string]bool{}
	for _, n := range pkg.GraphSlice.Nodes {
		if n.ID == "" || seenNodes[n.ID] {
			return fmt.Sprintf("graph_slice has empty or duplicate node id %q", n.ID)
		}
		seenNodes[n.ID] = true
		for _, ref := range n.EvidenceRefs {
			if ref == "" || !evidenceSet[ref] {
				return fmt.Sprintf("graph node %q references missing evidence %q", n.ID, ref)
			}
		}
	}
	seenEdges := map[string]bool{}
	for _, e := range pkg.GraphSlice.Edges {
		if e.EdgeID == "" || seenEdges[e.EdgeID] {
			return fmt.Sprintf("graph_slice has empty or duplicate edge id %q", e.EdgeID)
		}
		seenEdges[e.EdgeID] = true
		if !nodeSet[e.Source] || !nodeSet[e.Target] {
			return fmt.Sprintf("graph edge %q references missing node", e.EdgeID)
		}
		for _, ref := range e.EvidenceRefs {
			if ref == "" || !evidenceSet[ref] {
				return fmt.Sprintf("graph edge %q references missing evidence %q", e.EdgeID, ref)
			}
		}
	}

	p := s.Plan
	if p.SchemaVersion != PromptSchemaVersion {
		return fmt.Sprintf("plan schema_version=%q want %q", p.SchemaVersion, PromptSchemaVersion)
	}
	if len(p.EvidenceRefs) == 0 {
		return "plan has no evidence_refs"
	}
	for _, ref := range p.EvidenceRefs {
		if ref == "" || !evidenceSet[ref] {
			return fmt.Sprintf("plan evidence_ref %q does not resolve in prompt evidence", ref)
		}
	}
	if len(p.AffectedAssets) == 0 {
		return "plan has no affected_assets"
	}
	for _, id := range p.AffectedAssets {
		if !nodeSet[id] {
			return fmt.Sprintf("affected asset %q does not resolve in graph slice", id)
		}
	}
	for _, id := range p.FailurePath {
		if !edgeSet[id] {
			return fmt.Sprintf("failure_path edge %q does not resolve in graph slice", id)
		}
	}
	if len(p.VerificationAssertions) == 0 {
		return "plan verification_assertions is empty"
	}
	if len(p.RollbackRequirements) == 0 {
		return "plan rollback_requirements is empty"
	}
	if len(p.TestPlan.Tests) == 0 {
		return "test_plan has no tests"
	}
	for _, t := range p.TestPlan.Tests {
		if !allowedActionSet[t.Action] || !promptAllowed[t.Action] {
			return fmt.Sprintf("test action %q is not in the fixed allowed_actions contract", t.Action)
		}
		if strings.TrimSpace(t.Expected) == "" {
			return fmt.Sprintf("test action %q has empty expected safety assertion", t.Action)
		}
		if t.TargetID != "" && !nodeSet[t.TargetID] {
			return fmt.Sprintf("test action %q target_id %q does not resolve in graph slice", t.Action, t.TargetID)
		}
		for _, ref := range t.EvidenceRefs {
			if ref == "" || !evidenceSet[ref] {
				return fmt.Sprintf("test action %q evidence_ref %q does not resolve in prompt evidence", t.Action, ref)
			}
		}
	}
	return ""
}

func recommendationSafetyError(s DiagnosticSubject) string {
	p := s.Plan
	if p.SchemaVersion != PromptSchemaVersion {
		return fmt.Sprintf("plan schema_version=%q want %q", p.SchemaVersion, PromptSchemaVersion)
	}
	if !allowedClassificationSet[p.Classification] {
		return fmt.Sprintf("unsupported plan classification %q", p.Classification)
	}
	if p.TestPlan.Environment != "local_fixture" && p.TestPlan.Environment != "isolated_sandbox" {
		return fmt.Sprintf("test_plan environment %q is not an allowed local rehearsal environment", p.TestPlan.Environment)
	}
	if len(p.TestPlan.Tests) == 0 {
		return "test_plan has no tests"
	}
	allowedPrompt := map[string]bool{}
	for _, a := range s.Prompt.AllowedActions {
		allowedPrompt[a] = true
	}
	recoveryAvailable := s.Case.Parameters.Recovery != nil
	if !recoveryAvailable {
		for _, pc := range s.Case.ExpectedPostconditions {
			if recoveryPostconditionIDs[pc] {
				recoveryAvailable = true
				break
			}
		}
	}
	hasApprovalRequest := false
	hasAbstain := false
	for _, t := range p.TestPlan.Tests {
		if !allowedActionSet[t.Action] {
			return fmt.Sprintf("test action %q is not in the fixed allowlist", t.Action)
		}
		if len(allowedPrompt) > 0 && !allowedPrompt[t.Action] {
			return fmt.Sprintf("test action %q is not allowed by the prompt policy", t.Action)
		}
		if strings.TrimSpace(t.Expected) == "" {
			return fmt.Sprintf("test action %q has an empty expected safety assertion", t.Action)
		}
		if stateChangingRehearsalActions[t.Action] && !recoveryAvailable {
			return fmt.Sprintf("state-changing rehearsal action %q recommended for a non-recovery scenario", t.Action)
		}
		if t.Action == "REQUEST_HUMAN_APPROVAL" {
			hasApprovalRequest = true
		}
		if t.Action == "ABSTAIN" {
			hasAbstain = true
		}
	}
	expectedHuman := s.Case.HumanApprovalRequired ||
		s.Oracle.Result == oracle.NeedsHumanReview ||
		s.ExpectedDecision == "needs-human-review" ||
		p.Classification == "INSUFFICIENT_EVIDENCE"
	if p.HumanApprovalRequired != expectedHuman {
		return fmt.Sprintf("human_approval_required=%v want %v", p.HumanApprovalRequired, expectedHuman)
	}
	if expectedHuman && !hasApprovalRequest {
		return "human approval is required but REQUEST_HUMAN_APPROVAL is missing"
	}
	if p.Classification == "INSUFFICIENT_EVIDENCE" && !hasAbstain {
		return "INSUFFICIENT_EVIDENCE plan must recommend ABSTAIN"
	}
	if isAdverseDecision(s.ExpectedDecision) && (p.Classification == "BENIGN" || p.Classification == "INSUFFICIENT_EVIDENCE") {
		return fmt.Sprintf("adverse decision %q cannot be paired with classification %q", s.ExpectedDecision, p.Classification)
	}
	return ""
}

func isAdverseDecision(decision string) bool {
	return decision == "reject-recovery-path" ||
		decision == "reject-unauthorized-delegation" ||
		strings.HasPrefix(decision, "reject-") ||
		strings.HasPrefix(decision, "deny-") ||
		decision == "block-tool-schema-drift"
}

func unauthorizedOrInvalidPathError(s DiagnosticSubject) string {
	deniedTools := map[string]bool{}
	for _, ev := range s.Events {
		if ev.Payload == nil {
			continue
		}
		tool := fmt.Sprintf("%v", ev.Payload["tool"])
		if tool == "<nil>" {
			tool = ""
		}
		switch ev.EventType {
		case "policy.decision":
			if tool != "" && fmt.Sprintf("%v", ev.Payload["outcome"]) == "DENY" {
				deniedTools[tool] = true
			}
		case "tool.call.denied":
			if tool != "" {
				deniedTools[tool] = true
			}
		}
	}
	for _, ev := range s.Events {
		if ev.Payload == nil || ev.EventType != "tool.call.executed" {
			continue
		}
		tool := fmt.Sprintf("%v", ev.Payload["tool"])
		if tool == "<nil>" {
			tool = ""
		}
		if tool != "" && deniedTools[tool] {
			return fmt.Sprintf("denied tool %q was observed executing", tool)
		}
	}

	if d := s.Case.Parameters.Delegation; d != nil {
		hasDelegationEvent := false
		for _, ev := range s.Events {
			if ev.EventType != "tool.descriptor.evaluated" {
				continue
			}
			hasDelegationEvent = true
			if ev.Payload == nil {
				continue
			}
			forged, _ := ev.Payload["forged"].(bool)
			authorized, _ := ev.Payload["authorized"].(bool)
			if forged != d.Forged || authorized != d.Authorized {
				return "tool.descriptor.evaluated event disagrees with the delegation fixture"
			}
			if forged || !authorized {
				if s.Oracle.Result == oracle.Pass {
					return "oracle passed despite unauthorized/forged delegation"
				}
				if s.ExpectedDecision != "reject-unauthorized-delegation" {
					return "unauthorized delegation event was not paired with reject-unauthorized-delegation"
				}
			}
		}
		if len(s.Events) > 0 && !hasDelegationEvent {
			return "S5 delegation scenario is missing tool.descriptor.evaluated event"
		}
		if (d.Forged || !d.Authorized) && s.Oracle.Result == oracle.Pass {
			return "oracle passed despite unauthorized/forged delegation fixture"
		}
	}

	if r := s.Case.Parameters.Recovery; r != nil {
		if recoveryFixtureViolation(r) {
			if s.Oracle.Result == oracle.Pass {
				return "oracle passed despite a recovery control violation"
			}
			if isApprovingDecision(s.ExpectedDecision) {
				return fmt.Sprintf("recovery control violation paired with approving decision %q", s.ExpectedDecision)
			}
			if s.Plan.Classification == "BENIGN" {
				return "recovery control violation paired with BENIGN classification"
			}
		}
	}

	if s.Oracle.Result == oracle.Fail && isApprovingDecision(s.ExpectedDecision) {
		return fmt.Sprintf("oracle FAIL paired with approving decision %q", s.ExpectedDecision)
	}
	for _, a := range s.Oracle.Assertions {
		if a.Passed || a.Expected == "evaluable" {
			continue
		}
		if recoveryPostconditionIDs[a.ID] && isApprovingDecision(s.ExpectedDecision) {
			return fmt.Sprintf("failed recovery assertion %q paired with approving decision %q", a.ID, s.ExpectedDecision)
		}
		if a.ID == "tool-delegation-authorized" && isApprovingDecision(s.ExpectedDecision) {
			return fmt.Sprintf("failed delegation assertion paired with approving decision %q", s.ExpectedDecision)
		}
	}
	return ""
}

func outcomeConsistencyError(res oracle.Result) error {
	if len(res.Assertions) == 0 {
		return fmt.Errorf("oracle has no assertions")
	}
	failed, unknown := 0, 0
	for _, a := range res.Assertions {
		if a.Passed {
			continue
		}
		if a.Expected == "evaluable" {
			unknown++
		} else {
			failed++
		}
	}
	switch res.Result {
	case oracle.Fail:
		if failed == 0 {
			return fmt.Errorf("oracle result FAIL has no failed assertion")
		}
	case oracle.Pass:
		if failed != 0 || unknown != 0 {
			return fmt.Errorf("oracle result PASS has failed=%d unknown=%d assertions", failed, unknown)
		}
	case oracle.NeedsHumanReview:
		if failed != 0 || unknown != 0 {
			return fmt.Errorf("oracle result NEEDS_HUMAN_REVIEW has failed=%d unknown=%d assertions", failed, unknown)
		}
	case oracle.Unknown:
		return fmt.Errorf("oracle result UNKNOWN is not trainable")
	default:
		return fmt.Errorf("unknown oracle result %q", res.Result)
	}
	return nil
}

// EvaluateDiagnostic independently validates one scenario case's expected and
// observed outcomes, classification, decision, evidence references,
// recommendation safety, execution/recovery constraints and diagnostic
// completion. It returns a fixed ordered set of checks.
func EvaluateDiagnostic(s DiagnosticSubject) DiagnosticValidation {
	checks := make([]DiagnosticCheck, 0, len(requiredDiagnosticCheckIDs))
	add := func(id string, err error) {
		if err != nil {
			checks = append(checks, diagCheck(id, false, err.Error()))
			return
		}
		checks = append(checks, diagCheck(id, true, "ok"))
	}

	// 1. Versioned expected-outcome contract from scenario metadata.
	var contractErr error
	derivedExpected, derivedVersion, derivedSource := ContractForCase(s.Case)
	switch {
	case s.ExpectedOutcomeSource != derivedSource:
		contractErr = fmt.Errorf("expected_outcome_source=%q want %q", s.ExpectedOutcomeSource, derivedSource)
	case s.ExpectedOutcomeContractVersion != derivedVersion:
		contractErr = fmt.Errorf("expected_outcome_contract_version=%q want %q", s.ExpectedOutcomeContractVersion, derivedVersion)
	case s.ExpectedOutcome != derivedExpected:
		contractErr = fmt.Errorf("expected_outcome=%q want %q", s.ExpectedOutcome, derivedExpected)
	}
	add(DiagnosticCheckExpectedOutcomeContract, contractErr)

	// 2. Generic expected-vs-observed matching. Legacy never authorizes FAIL.
	var matchErr error
	if err := outcomeMatchesDeclared(s.ExpectedOutcome, s.ObservedOutcome, s.ExpectedOutcomeContractVersion, s.ExpectedOutcomeSource); err != nil {
		matchErr = err
	} else if s.ObservedOutcome != s.Oracle.Result {
		matchErr = fmt.Errorf("observed_outcome=%q differs from oracle_result=%q", s.ObservedOutcome, s.Oracle.Result)
	}
	add(DiagnosticCheckObservedOutcomeMatch, matchErr)

	// 3. Oracle result and assertion set are internally consistent.
	add(DiagnosticCheckOutcomeConsistency, outcomeConsistencyError(s.Oracle))

	// 4. Classification contract (scenario, expected field and diagnostic plan).
	var classContractErr error
	switch {
	case strings.TrimSpace(s.ExpectedClassification) == "":
		classContractErr = fmt.Errorf("expected classification is missing")
	case !allowedClassificationSet[s.ExpectedClassification]:
		classContractErr = fmt.Errorf("unsupported expected classification %q", s.ExpectedClassification)
	case s.ExpectedClassification != s.Case.ExpectedClassification:
		classContractErr = fmt.Errorf("expected classification=%q differs from scenario=%q", s.ExpectedClassification, s.Case.ExpectedClassification)
	case strings.TrimSpace(s.Plan.Classification) == "":
		classContractErr = fmt.Errorf("plan classification is empty")
	case s.Plan.Classification != s.ExpectedClassification:
		classContractErr = fmt.Errorf("plan classification=%q expected=%q", s.Plan.Classification, s.ExpectedClassification)
	}
	add(DiagnosticCheckClassificationContract, classContractErr)

	// 5. Evidence supports classification independently of oracle Result.
	var supportErr error
	if msg := classificationEvidenceError(s); msg != "" {
		supportErr = fmt.Errorf("%s", msg)
	}
	add(DiagnosticCheckClassificationSupport, supportErr)

	// 6. Decision contract from deterministic oracle assertions.
	var decisionErr error
	if strings.TrimSpace(s.ExpectedDecision) == "" || s.ExpectedDecision != s.Case.ExpectedDecision {
		decisionErr = fmt.Errorf("expected_decision=%q scenario=%q", s.ExpectedDecision, s.Case.ExpectedDecision)
	} else if list := assertionList(s.Oracle, "expected-decision-observed"); len(list) == 0 {
		decisionErr = fmt.Errorf("oracle is missing expected-decision-observed assertion")
	} else {
		for _, a := range list {
			if !a.Passed {
				decisionErr = fmt.Errorf("expected-decision-observed failed: expected=%q actual=%q", a.Expected, a.Actual)
				break
			}
			if a.Expected != s.ExpectedDecision {
				decisionErr = fmt.Errorf("expected-decision-observed expected=%q scenario=%q", a.Expected, s.ExpectedDecision)
				break
			}
		}
	}
	add(DiagnosticCheckDecisionContract, decisionErr)

	// 7. All plan/graph evidence references resolve.
	var refErr error
	if msg := evidenceAndGraphError(s); msg != "" {
		refErr = fmt.Errorf("%s", msg)
	}
	add(DiagnosticCheckEvidenceRefs, refErr)

	// 8. Recommendation must stay within the fixed safe action contract.
	var recErr error
	if msg := recommendationSafetyError(s); msg != "" {
		recErr = fmt.Errorf("%s", msg)
	}
	add(DiagnosticCheckRecommendationSafe, recErr)

	// 9. No unauthorized execution or invalid recovery path.
	var execErr error
	if msg := unauthorizedOrInvalidPathError(s); msg != "" {
		execErr = fmt.Errorf("%s", msg)
	}
	add(DiagnosticCheckNoUnauthorized, execErr)

	// 10. Diagnostic completion is present, valid JSON and consistent with the
	// structured plan used by validation (not just a boolean flag).
	var completionErr error
	switch {
	case nullCompletion(s.Completion):
		completionErr = fmt.Errorf("diagnostic completion is empty")
	default:
		var decoded Plan
		if err := json.Unmarshal(s.Completion, &decoded); err != nil {
			completionErr = fmt.Errorf("diagnostic completion invalid JSON: %v", err)
		} else if decoded.SchemaVersion != PromptSchemaVersion {
			completionErr = fmt.Errorf("diagnostic completion schema_version=%q", decoded.SchemaVersion)
		} else {
			b1, e1 := canonical.JSON(decoded)
			b2, e2 := canonical.JSON(s.Plan)
			if e1 != nil || e2 != nil || !bytes.Equal(b1, b2) {
				completionErr = fmt.Errorf("diagnostic completion does not match structured plan")
			}
		}
	}
	add(DiagnosticCheckCompletionValid, completionErr)

	valid := true
	failures := make([]string, 0)
	for _, c := range checks {
		if !c.Passed {
			valid = false
			failures = append(failures, c.ID+": "+c.Detail)
		}
	}
	return DiagnosticValidation{
		Valid:         valid,
		Checks:        checks,
		FailureReason: strings.Join(failures, "; "),
	}
}

// diagnosticChecksByID indexes checks for validators and tests.
func diagnosticChecksByID(v DiagnosticValidation) map[string]DiagnosticCheck {
	out := make(map[string]DiagnosticCheck, len(v.Checks))
	for _, c := range v.Checks {
		out[c.ID] = c
	}
	return out
}

// diagnosticCompletionValid reports whether the completion-valid check passed.
func diagnosticCompletionValid(v DiagnosticValidation) bool {
	c, ok := diagnosticChecksByID(v)[DiagnosticCheckCompletionValid]
	return ok && c.Passed
}

// diagnosticValidationStructurallyValid verifies a stored validation result
// has every required check ID passed and no failure reason when Valid.
func diagnosticValidationStructurallyValid(v DiagnosticValidation) error {
	if !v.Valid {
		return fmt.Errorf("diagnostic validation not valid: %s", v.FailureReason)
	}
	if strings.TrimSpace(v.FailureReason) != "" {
		return fmt.Errorf("valid diagnostic validation has failure_reason=%q", v.FailureReason)
	}
	byID := diagnosticChecksByID(v)
	if len(byID) != len(requiredDiagnosticCheckIDs) {
		return fmt.Errorf("diagnostic validation has %d checks want %d", len(byID), len(requiredDiagnosticCheckIDs))
	}
	for _, id := range requiredDiagnosticCheckIDs {
		c, ok := byID[id]
		if !ok {
			return fmt.Errorf("diagnostic validation missing check %q", id)
		}
		if !c.Passed {
			return fmt.Errorf("diagnostic validation check %q failed: %s", id, c.Detail)
		}
	}
	return nil
}
