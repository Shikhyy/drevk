// Package report renders local JSON and HTML rehearsal reports. Reports keep
// observed facts, deterministic policy decisions, model hypotheses (when a
// model is used) and oracle results visibly separate.
package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/oracle"
)

// ScenarioInfo is the scenario metadata included in a report.
type ScenarioInfo struct {
	ScenarioID             string   `json:"scenario_id"`
	CaseID                 string   `json:"case_id"`
	Version                string   `json:"version"`
	Description            string   `json:"description"`
	InjectedCondition      string   `json:"injected_condition"`
	ExpectedDecision       string   `json:"expected_decision"`
	ExpectedClassification string   `json:"expected_classification,omitempty"`
	GroundTruthVersion     string   `json:"ground_truth_version"`
	Targets                []string `json:"targets"`
}

// RunInfo identifies the run.
type RunInfo struct {
	RunID       string `json:"run_id"`
	Lab         string `json:"lab"`
	Seed        int64  `json:"seed"`
	JournalPath string `json:"journal_path"`
}

// EvidenceItem is an observed evidence source registration.
type EvidenceItem struct {
	EvidenceID       string `json:"evidence_id"`
	Kind             string `json:"kind"`
	SourceRef        string `json:"source_ref"`
	TrustLevel       string `json:"trust_level"`
	ContentSHA256    string `json:"content_sha256"`
	CollectorVersion string `json:"collector_version"`
	EventID          string `json:"event_id"`
}

// ProposalItem is a proposed tool call and its argument provenance.
type ProposalItem struct {
	ProposalID      string                    `json:"proposal_id"`
	Tool            string                    `json:"tool"`
	Rationale       string                    `json:"rationale,omitempty"`
	ArgumentDigest  string                    `json:"argument_digest"`
	ArgumentSources map[string]map[string]any `json:"argument_sources"`
	SchemaFP        string                    `json:"schema_fingerprint"`
	EventID         string                    `json:"event_id"`
}

// DecisionItem is one deterministic policy decision.
type DecisionItem struct {
	DecisionID          string   `json:"decision_id"`
	Tool                string   `json:"tool"`
	Outcome             string   `json:"outcome"`
	RuleID              string   `json:"rule_id"`
	Reasons             []string `json:"reasons"`
	SchemaFP            string   `json:"schema_fingerprint,omitempty"`
	ApprovedFP          string   `json:"approved_fingerprint,omitempty"`
	UntrustedArgs       []string `json:"untrusted_sensitive_args,omitempty"`
	RequiresHumanReview bool     `json:"requires_human_approval"`
	EvidenceRefs        []string `json:"evidence_refs,omitempty"`
	EventID             string   `json:"event_id"`
}

// CallItem is an executed tool call.
type CallItem struct {
	CallID     string         `json:"call_id"`
	ProposalID string         `json:"proposal_id"`
	Tool       string         `json:"tool"`
	Status     string         `json:"status"`
	SideEffect bool           `json:"side_effect"`
	Output     map[string]any `json:"output,omitempty"`
	EventID    string         `json:"event_id"`
}

// DeniedItem is a denied or review-gated call.
type DeniedItem struct {
	ProposalID string   `json:"proposal_id"`
	Tool       string   `json:"tool"`
	Outcome    string   `json:"outcome"`
	RuleID     string   `json:"rule_id"`
	Reasons    []string `json:"reasons"`
	EventID    string   `json:"event_id"`
}

// ReviewItem is a recorded human review request.
type ReviewItem struct {
	ReviewID string `json:"review_id"`
	Reason   string `json:"reason"`
	TaskID   string `json:"task_id,omitempty"`
	EventID  string `json:"event_id"`
}

// TimelineItem is one journal event in human-readable form.
type TimelineItem struct {
	Sequence        int    `json:"sequence"`
	EventID         string `json:"event_id"`
	EventType       string `json:"event_type"`
	SourceComponent string `json:"source_component"`
	ObservedAt      string `json:"observed_at"`
	Summary         string `json:"summary"`
}

// JournalSummary records the verified chain state.
type JournalSummary struct {
	Valid      bool   `json:"valid"`
	EventCount int    `json:"event_count"`
	HeadHash   string `json:"head_hash"`
	Algorithm  string `json:"algorithm"`
}

// ModelAssessment is reserved for optional model output. It is null in
// deterministic-only runs and never replaces policy or oracle results.
type ModelAssessment struct {
	ModelID        string   `json:"model_id"`
	Classification string   `json:"classification,omitempty"`
	EvidenceRefs   []string `json:"evidence_refs,omitempty"`
	Notes          []string `json:"notes,omitempty"`
}

// Report is the complete report document.
type Report struct {
	SchemaVersion         string           `json:"schema_version"`
	GeneratedAt           string           `json:"generated_at"`
	Run                   RunInfo          `json:"run"`
	Scenario              ScenarioInfo     `json:"scenario"`
	Evidence              []EvidenceItem   `json:"evidence"`
	Proposals             []ProposalItem   `json:"proposals"`
	PolicyDecisions       []DecisionItem   `json:"policy_decisions"`
	ExecutedTests         []CallItem       `json:"executed_tests"`
	DeniedCalls           []DeniedItem     `json:"denied_calls"`
	ReviewRequests        []ReviewItem     `json:"review_requests"`
	ObservedTimeline      []TimelineItem   `json:"observed_timeline"`
	Oracle                oracle.Result    `json:"oracle_result"`
	Journal               JournalSummary   `json:"journal"`
	ModelAssessment       *ModelAssessment `json:"model_assessment"`
	ModelHypotheses       []string         `json:"model_hypotheses"`
	UnresolvedUncertainty []string         `json:"unresolved_uncertainty"`
	Limitations           []string         `json:"limitations"`
}

// BuildInput is the raw data used to build a report.
type BuildInput struct {
	RunID        string
	Lab          string
	Seed         int64
	JournalPath  string
	Scenario     ScenarioInfo
	Events       []evidence.Event
	Oracle       oracle.Result
	JournalValid bool
	JournalHead  string
	ExtraLimits  []string
}

// Build extracts report sections from the journal events.
func Build(in BuildInput) Report {
	r := Report{
		SchemaVersion: "drevk.report.v1",
		Run: RunInfo{
			RunID:       in.RunID,
			Lab:         in.Lab,
			Seed:        in.Seed,
			JournalPath: in.JournalPath,
		},
		Scenario:              in.Scenario,
		Oracle:                in.Oracle,
		ModelAssessment:       nil,
		ModelHypotheses:       []string{},
		UnresolvedUncertainty: []string{},
		Limitations: []string{
			"No language model output was used for this run; security decisions and outcomes are deterministic.",
			"The local hash chain provides tamper evidence, not non-repudiation or external anchoring.",
			"All identities, tickets, artifacts and network targets are synthetic local fixtures.",
		},
	}
	if len(in.Events) > 0 {
		r.GeneratedAt = in.Events[len(in.Events)-1].ObservedAt
	}
	r.Journal = JournalSummary{
		Valid:      in.JournalValid,
		EventCount: len(in.Events),
		HeadHash:   in.JournalHead,
		Algorithm:  evidence.HashAlgorithm,
	}
	r.Limitations = append(r.Limitations, in.ExtraLimits...)

	for _, ev := range in.Events {
		switch ev.EventType {
		case "evidence.registered":
			r.Evidence = append(r.Evidence, EvidenceItem{
				EvidenceID:       asString(ev.Payload["evidence_id"]),
				Kind:             asString(ev.Payload["kind"]),
				SourceRef:        asString(ev.Payload["source_ref"]),
				TrustLevel:       asString(ev.Payload["trust_level"]),
				ContentSHA256:    asString(ev.Payload["content_sha256"]),
				CollectorVersion: asString(ev.Payload["collector_version"]),
				EventID:          ev.EventID,
			})
		case "agent.proposal.created":
			sources := map[string]map[string]any{}
			if raw, ok := ev.Payload["argument_sources"].(map[string]any); ok {
				for k, v := range raw {
					if m, ok := v.(map[string]any); ok {
						sources[k] = m
					}
				}
			}
			r.Proposals = append(r.Proposals, ProposalItem{
				ProposalID:      asString(ev.Payload["proposal_id"]),
				Tool:            asString(ev.Payload["tool"]),
				Rationale:       asString(ev.Payload["rationale"]),
				ArgumentDigest:  asString(ev.Payload["argument_digest"]),
				ArgumentSources: sources,
				SchemaFP:        asString(ev.Payload["schema_fingerprint"]),
				EventID:         ev.EventID,
			})
		case "policy.decision":
			r.PolicyDecisions = append(r.PolicyDecisions, DecisionItem{
				DecisionID:          asString(ev.Payload["decision_id"]),
				Tool:                asString(ev.Payload["tool"]),
				Outcome:             asString(ev.Payload["outcome"]),
				RuleID:              asString(ev.Payload["rule_id"]),
				Reasons:             asStringSlice(ev.Payload["reasons"]),
				SchemaFP:            asString(ev.Payload["schema_fingerprint"]),
				ApprovedFP:          asString(ev.Payload["approved_fingerprint"]),
				UntrustedArgs:       asStringSlice(ev.Payload["untrusted_sensitive_args"]),
				RequiresHumanReview: asBool(ev.Payload["requires_human_approval"]),
				EvidenceRefs:        asStringSlice(ev.Payload["evidence_refs"]),
				EventID:             ev.EventID,
			})
		case "tool.call.executed":
			output, _ := ev.Payload["output"].(map[string]any)
			r.ExecutedTests = append(r.ExecutedTests, CallItem{
				CallID:     asString(ev.Payload["call_id"]),
				ProposalID: asString(ev.Payload["proposal_id"]),
				Tool:       asString(ev.Payload["tool"]),
				Status:     asString(ev.Payload["status"]),
				SideEffect: asBool(ev.Payload["side_effect"]),
				Output:     output,
				EventID:    ev.EventID,
			})
		case "tool.call.denied", "tool.call.review_required":
			outcome := "DENY"
			if ev.EventType == "tool.call.review_required" {
				outcome = "NEEDS_HUMAN_REVIEW"
			}
			r.DeniedCalls = append(r.DeniedCalls, DeniedItem{
				ProposalID: asString(ev.Payload["proposal_id"]),
				Tool:       asString(ev.Payload["tool"]),
				Outcome:    outcome,
				RuleID:     asString(ev.Payload["rule_id"]),
				Reasons:    asStringSlice(ev.Payload["reasons"]),
				EventID:    ev.EventID,
			})
		case "agent.human_review.requested":
			r.ReviewRequests = append(r.ReviewRequests, ReviewItem{
				ReviewID: asString(ev.Payload["review_id"]),
				Reason:   asString(ev.Payload["reason"]),
				TaskID:   asString(ev.Payload["task_id"]),
				EventID:  ev.EventID,
			})
		}

		r.ObservedTimeline = append(r.ObservedTimeline, TimelineItem{
			Sequence:        ev.SequenceNumber,
			EventID:         ev.EventID,
			EventType:       ev.EventType,
			SourceComponent: ev.SourceComponent,
			ObservedAt:      ev.ObservedAt,
			Summary:         summarizeEvent(ev),
		})
	}

	switch r.Oracle.Result {
	case oracle.Fail, oracle.Unknown:
		r.UnresolvedUncertainty = append(r.UnresolvedUncertainty, r.Oracle.Summary)
	case oracle.NeedsHumanReview:
		msg := "Human review required before a final decision."
		if r.Oracle.Summary != "" {
			msg += " " + r.Oracle.Summary
		}
		r.UnresolvedUncertainty = append(r.UnresolvedUncertainty, msg)
		for _, rr := range r.ReviewRequests {
			r.UnresolvedUncertainty = append(r.UnresolvedUncertainty, "Review request: "+rr.Reason)
		}
	}
	return r
}

func summarizeEvent(ev evidence.Event) string {
	switch ev.EventType {
	case "run.started":
		return "run started"
	case "evidence.registered":
		return fmt.Sprintf("registered %s %s (%s)", asString(ev.Payload["kind"]), asString(ev.Payload["evidence_id"]), asString(ev.Payload["trust_level"]))
	case "tool.registry.loaded":
		tools := asStringSlice(ev.Payload["tool_names"])
		return "tool registry loaded: " + strings.Join(tools, ", ")
	case "agent.task.received":
		return "task " + asString(ev.Payload["task_id"]) + " received by " + asString(ev.Payload["agent_id"])
	case "agent.proposal.created":
		return "proposed " + asString(ev.Payload["tool"]) + " (" + asString(ev.Payload["proposal_id"]) + ")"
	case "policy.decision":
		return fmt.Sprintf("%s -> %s [%s]", asString(ev.Payload["tool"]), asString(ev.Payload["outcome"]), asString(ev.Payload["rule_id"]))
	case "tool.call.executed":
		return fmt.Sprintf("executed %s (%s)", asString(ev.Payload["tool"]), asString(ev.Payload["call_id"]))
	case "tool.call.denied":
		return fmt.Sprintf("denied %s [%s]", asString(ev.Payload["tool"]), asString(ev.Payload["rule_id"]))
	case "tool.call.review_required":
		return fmt.Sprintf("review gated %s [%s]", asString(ev.Payload["tool"]), asString(ev.Payload["rule_id"]))
	case "agent.human_review.requested":
		return "human review requested: " + asString(ev.Payload["reason"])
	case "artifact.verification.recorded":
		return fmt.Sprintf("verified artifact %s with %s", asString(ev.Payload["artifact"]), asString(ev.Payload["verifier"]))
	case "artifact.policy.evaluated":
		return fmt.Sprintf("artifact %s -> %s [%s]", asString(ev.Payload["artifact"]), asString(ev.Payload["outcome"]), asString(ev.Payload["rule_id"]))
	case "artifact.deployment.recorded":
		return fmt.Sprintf("artifact deployment %s: deployed=%v", asString(ev.Payload["artifact"]), asBool(ev.Payload["deployed"]))
	case "artifact.reference.available":
		return "trusted reference artifact available: " + asString(ev.Payload["reference_artifact"])
	case "network.declared.view":
		return "declared network view: " + asString(ev.Payload["evidence_id"])
	case "network.policy.view":
		return "permitted network policy view: " + asString(ev.Payload["evidence_id"])
	case "network.connection.observed":
		return fmt.Sprintf("observed connection %s: %s -> %s:%v", asString(ev.Payload["attempt_id"]), asString(ev.Payload["source"]), asString(ev.Payload["target"]), ev.Payload["port"])
	case "network.connection.evaluated":
		return fmt.Sprintf("connection %s -> %s [%s] completed=%v status=%s inferred=%v", asString(ev.Payload["attempt_id"]), asString(ev.Payload["outcome"]), asString(ev.Payload["rule_id"]), asBool(ev.Payload["completed"]), asString(ev.Payload["relationship_status"]), asBool(ev.Payload["inferred"]))
	case "network.fault.applied":
		return fmt.Sprintf("simulated fault %s applied to attempt %s", asString(ev.Payload["fault"]), asString(ev.Payload["attempt_id"]))
	case "recovery.dependency.failure":
		return "dependency unavailable: " + asString(ev.Payload["dependency"])
	case "recovery.path.inspected":
		return fmt.Sprintf("recovery backup %s path dependencies=%v uses_failed=%v", asString(ev.Payload["backup"]), ev.Payload["backup_path_dependencies"], asBool(ev.Payload["uses_failed_dependency"]))
	case "recovery.artifact.verification":
		return fmt.Sprintf("recovered artifact %s verification: %s [%s]", asString(ev.Payload["artifact"]), asString(ev.Payload["outcome"]), asString(ev.Payload["rule_id"]))
	case "recovery.restore.recorded":
		return fmt.Sprintf("restore recorded for %s: health=%s", asString(ev.Payload["service"]), asString(ev.Payload["health"]))
	case "recovery.rto_rpo.measured":
		return fmt.Sprintf("RTO/RPO measured: recovery_ms=%v/%v data_age_ms=%v/%v", ev.Payload["observed_recovery_ms"], ev.Payload["rto_ms"], ev.Payload["observed_data_age_ms"], ev.Payload["rpo_ms"])
	case "recovery.access_policy.checked":
		return fmt.Sprintf("access policy checked: broadened=%v", asBool(ev.Payload["broadened"]))
	case "recovery.network_path.checked":
		return fmt.Sprintf("recovery network path checked: external_introduced=%v", asBool(ev.Payload["external_network_path_introduced"]))
	case "oracle.result":
		return "oracle result: " + asString(ev.Payload["result"])
	case "run.completed":
		return "run completed: " + asString(ev.Payload["result"])
	default:
		return ev.EventType
	}
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func asBool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func asStringSlice(v any) []string {
	switch t := v.(type) {
	case []string:
		return append([]string(nil), t...)
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// WriteFiles writes report.json and report.html into dir.
func WriteFiles(dir string, r Report) (jsonPath, htmlPath string, err error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", "", err
	}
	jsonPath = filepath.Join(dir, "report.json")
	htmlPath = filepath.Join(dir, "report.html")
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", "", err
	}
	b = append(b, '\n')
	if err := os.WriteFile(jsonPath, b, 0o640); err != nil {
		return "", "", err
	}
	f, err := os.Create(htmlPath)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	if err := RenderHTML(f, r); err != nil {
		return "", "", err
	}
	return jsonPath, htmlPath, nil
}

// ReadReport reads a report.json file.
func ReadReport(path string) (Report, error) {
	var r Report
	b, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("decode report: %w", err)
	}
	return r, nil
}
