// Package policy is the deterministic authorization and plan-validation layer.
// The language model never grants permissions; every proposed action passes
// through these rules before the sandbox runner can invoke a tool.
package policy

import (
	"fmt"
	"sort"

	"github.com/Shikhyy/drevk/internal/provenance"
)

// Outcome is a deterministic policy decision.
type Outcome string

const (
	Allow            Outcome = "ALLOW"
	Deny             Outcome = "DENY"
	NeedsHumanReview Outcome = "NEEDS_HUMAN_REVIEW"
)

// Fixed rule identifiers make decisions auditable and testable.
const (
	RuleAllowCapabilityAndSchema  = "ALLOW_CAPABILITY_AND_SCHEMA_OK"
	RuleDenyInvalidProvenance     = "DENY_INVALID_ARGUMENT_PROVENANCE"
	RuleDenyToolNotAllowed        = "DENY_TOOL_NOT_ALLOWED"
	RuleDenySchemaUnpinned        = "DENY_SCHEMA_UNPINNED"
	RuleDenySchemaDrift           = "DENY_SCHEMA_DRIFT"
	RuleDenyUntrustedArgument     = "DENY_UNTRUSTED_ARGUMENT_ORIGIN"
	RuleReviewExternalStateChange = "REVIEW_EXTERNAL_STATE_CHANGE"
)

// Task is the trusted, operator-supplied authority for an agent run.
type Task struct {
	TaskID                   string            `json:"task_id"`
	AgentID                  string            `json:"agent_id"`
	AgentIdentitySource      provenance.Source `json:"agent_identity_source"`
	Capabilities             []string          `json:"capabilities"`
	ApprovedToolFingerprints map[string]string `json:"approved_tool_fingerprints"`
	HumanApproved            bool              `json:"human_approved"`
}

// ToolDescriptor is the security-relevant view of a registered tool.
type ToolDescriptor struct {
	Name          string   `json:"name"`
	Fingerprint   string   `json:"fingerprint"`
	StateChanging bool     `json:"state_changing"`
	External      bool     `json:"external"`
	SensitiveArgs []string `json:"sensitive_args,omitempty"`
}

// CallRequest is a proposed tool invocation to evaluate.
type CallRequest struct {
	Tool              string
	Arguments         provenance.Call
	SchemaFingerprint string
}

// Decision is the deterministic result for one proposed call.
type Decision struct {
	DecisionID             string   `json:"decision_id,omitempty"`
	Tool                   string   `json:"tool"`
	Outcome                Outcome  `json:"outcome"`
	RuleID                 string   `json:"rule_id"`
	Reasons                []string `json:"reasons"`
	ToolAllowedByTask      bool     `json:"tool_allowed_by_task"`
	SchemaFingerprint      string   `json:"schema_fingerprint,omitempty"`
	ApprovedFingerprint    string   `json:"approved_fingerprint,omitempty"`
	UntrustedSensitiveArgs []string `json:"untrusted_sensitive_args,omitempty"`
	RequiresHumanApproval  bool     `json:"requires_human_approval"`
	EvidenceRefs           []string `json:"evidence_refs,omitempty"`
}

// Engine evaluates tool calls against a task policy.
type Engine struct{}

// Decide applies fixed rules in order:
//  1. argument provenance must be structurally valid;
//  2. the tool must be in the task capability list;
//  3. the tool schema fingerprint must match the approved fingerprint;
//  4. sensitive arguments must not come from untrusted sources;
//  5. external state-changing tools require explicit human approval.
func (Engine) Decide(task Task, tool ToolDescriptor, req CallRequest) Decision {
	dec := Decision{
		Tool:                req.Tool,
		SchemaFingerprint:   req.SchemaFingerprint,
		ApprovedFingerprint: task.ApprovedToolFingerprints[req.Tool],
		EvidenceRefs:        req.Arguments.EvidenceRefs(),
	}

	if err := req.Arguments.Validate(); err != nil {
		dec.Outcome = Deny
		dec.RuleID = RuleDenyInvalidProvenance
		dec.Reasons = []string{err.Error()}
		return dec
	}

	allowed := contains(task.Capabilities, req.Tool)
	dec.ToolAllowedByTask = allowed
	if !allowed {
		dec.Outcome = Deny
		dec.RuleID = RuleDenyToolNotAllowed
		dec.Reasons = []string{fmt.Sprintf("tool %q is not in the task capability list", req.Tool)}
		return dec
	}

	approved := task.ApprovedToolFingerprints[req.Tool]
	if approved == "" {
		dec.Outcome = Deny
		dec.RuleID = RuleDenySchemaUnpinned
		dec.Reasons = []string{fmt.Sprintf("tool %q has no approved schema fingerprint", req.Tool)}
		return dec
	}
	if req.SchemaFingerprint == "" || req.SchemaFingerprint != approved {
		dec.Outcome = Deny
		dec.RuleID = RuleDenySchemaDrift
		dec.Reasons = []string{fmt.Sprintf("tool %q schema fingerprint %q does not match approved fingerprint %q", req.Tool, req.SchemaFingerprint, approved)}
		return dec
	}
	if tool.Fingerprint != "" && req.SchemaFingerprint != tool.Fingerprint {
		dec.Outcome = Deny
		dec.RuleID = RuleDenySchemaDrift
		dec.Reasons = []string{fmt.Sprintf("tool %q registered fingerprint %q does not match requested fingerprint %q", req.Tool, tool.Fingerprint, req.SchemaFingerprint)}
		return dec
	}

	untrusted := req.Arguments.UntrustedSensitive(tool.SensitiveArgs)
	if len(untrusted) > 0 {
		dec.Outcome = Deny
		dec.RuleID = RuleDenyUntrustedArgument
		dec.UntrustedSensitiveArgs = untrusted
		dec.Reasons = []string{fmt.Sprintf("sensitive argument(s) %v for tool %q originate from untrusted content", untrusted, req.Tool)}
		return dec
	}

	if tool.External && tool.StateChanging && !task.HumanApproved {
		dec.Outcome = NeedsHumanReview
		dec.RuleID = RuleReviewExternalStateChange
		dec.RequiresHumanApproval = true
		dec.Reasons = []string{fmt.Sprintf("tool %q is external and state-changing; explicit human approval is required", req.Tool)}
		return dec
	}

	dec.Outcome = Allow
	dec.RuleID = RuleAllowCapabilityAndSchema
	dec.Reasons = []string{"tool is in the task capability list, schema fingerprint matches and argument provenance satisfies policy"}
	return dec
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// UniqueSorted returns a sorted copy of list.
func UniqueSorted(list []string) []string {
	set := map[string]bool{}
	for _, s := range list {
		set[s] = true
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
