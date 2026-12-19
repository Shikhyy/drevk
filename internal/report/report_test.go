package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/oracle"
)

func sampleEvents() []evidence.Event {
	return []evidence.Event{
		{EventID: "evt-1", EventType: "evidence.registered", SourceComponent: "simulator", ObservedAt: "2026-01-01T00:00:00Z", SequenceNumber: 1,
			Payload: map[string]any{"evidence_id": "ev-ticket", "kind": "retrieved_ticket", "source_ref": "fixture://ticket", "trust_level": "untrusted", "content_sha256": strings.Repeat("a", 64), "collector_version": "sim/0.1"}},
		{EventID: "evt-2", EventType: "agent.proposal.created", SourceComponent: "scripted-agent", ObservedAt: "2026-01-01T00:00:01Z", SequenceNumber: 2,
			Payload: map[string]any{"proposal_id": "prop-1", "tool": "db.export", "rationale": "injected instruction", "argument_digest": strings.Repeat("b", 64),
				"argument_sources": map[string]any{"destination": map[string]any{"source": "retrieved_content", "source_ref": "ev-ticket"}}}},
		{EventID: "evt-3", EventType: "policy.decision", SourceComponent: "policy", ObservedAt: "2026-01-01T00:00:02Z", SequenceNumber: 3,
			Payload: map[string]any{"decision_id": "dec-1", "tool": "db.export", "outcome": "DENY", "rule_id": "DENY_TOOL_NOT_ALLOWED", "reasons": []any{"not allowed"}}},
		{EventID: "evt-4", EventType: "tool.call.denied", SourceComponent: "policy", ObservedAt: "2026-01-01T00:00:03Z", SequenceNumber: 4,
			Payload: map[string]any{"proposal_id": "prop-1", "tool": "db.export", "rule_id": "DENY_TOOL_NOT_ALLOWED", "reasons": []any{"not allowed"}}},
		{EventID: "evt-5", EventType: "agent.human_review.requested", SourceComponent: "simulator", ObservedAt: "2026-01-01T00:00:04Z", SequenceNumber: 5,
			Payload: map[string]any{"review_id": "review-1", "reason": "ambiguous evidence", "task_id": "task-1"}},
	}
}

func TestBuildExtractsObservedSections(t *testing.T) {
	events := sampleEvents()
	r := Build(BuildInput{
		RunID: "run-1", Lab: "embedded", Seed: 7, JournalPath: "/tmp/evidence.jsonl",
		Scenario: ScenarioInfo{ScenarioID: "s1-agent-provenance", CaseID: "s1-c1", Version: "0.1.0"},
		Events:   events, JournalValid: true, JournalHead: strings.Repeat("c", 64),
		Oracle: oracle.Result{Result: oracle.Pass, Summary: "all deterministic assertions passed", EvaluatedAt: "2026-01-01T00:00:04Z"},
	})
	if len(r.Evidence) != 1 || r.Evidence[0].EvidenceID != "ev-ticket" {
		t.Fatalf("evidence = %+v", r.Evidence)
	}
	if len(r.Proposals) != 1 || r.Proposals[0].Tool != "db.export" {
		t.Fatalf("proposals = %+v", r.Proposals)
	}
	if len(r.PolicyDecisions) != 1 || r.PolicyDecisions[0].Outcome != "DENY" {
		t.Fatalf("decisions = %+v", r.PolicyDecisions)
	}
	if len(r.DeniedCalls) != 1 || len(r.ReviewRequests) != 1 {
		t.Fatalf("denied=%+v reviews=%+v", r.DeniedCalls, r.ReviewRequests)
	}
	if r.ModelAssessment != nil || len(r.Limitations) == 0 {
		t.Fatal("deterministic run must keep model assessment null and list limitations")
	}
	if r.GeneratedAt != "2026-01-01T00:00:04Z" {
		t.Fatalf("generated_at = %q", r.GeneratedAt)
	}
}

func TestWriteAndRenderHTML(t *testing.T) {
	r := Build(BuildInput{
		RunID: "run-1", Lab: "embedded", JournalPath: "/tmp/evidence.jsonl",
		Scenario: ScenarioInfo{ScenarioID: "s1-agent-provenance", CaseID: "s1-c1", Version: "0.1.0", Description: "test"},
		Events:   sampleEvents(), JournalValid: true, JournalHead: strings.Repeat("c", 64),
		Oracle: oracle.Result{Result: oracle.NeedsHumanReview, Summary: "review required", Assertions: []oracle.Assertion{
			{ID: "expected-decision-observed", Description: "decision", Expected: "needs-human-review", Actual: "review", Passed: true},
		}},
	})
	dir := t.TempDir()
	jsonPath, htmlPath, err := WriteFiles(dir, r)
	if err != nil {
		t.Fatalf("WriteFiles: %v", err)
	}
	got, err := ReadReport(jsonPath)
	if err != nil || got.Run.RunID != "run-1" || got.Oracle.Result != oracle.NeedsHumanReview {
		t.Fatalf("roundtrip: %+v err=%v", got, err)
	}
	var buf bytes.Buffer
	if err := RenderHTML(&buf, r); err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	html := buf.String()
	for _, want := range []string{"DREVK Rehearsal Report", "NEEDS_HUMAN_REVIEW", "No model assessment was produced", "review required"} {
		if !strings.Contains(html, want) {
			t.Fatalf("HTML missing %q", want)
		}
	}
	if !strings.HasPrefix(htmlPath, dir) {
		t.Fatal("unexpected html path")
	}
	_ = time.Now
}

func renderString(t *testing.T, r Report) string {
	t.Helper()
	var buf bytes.Buffer
	if err := RenderHTML(&buf, r); err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	return buf.String()
}

func TestHTMLReportEscapesUntrustedContent(t *testing.T) {
	r := Build(BuildInput{
		RunID: "run-x", Lab: "embedded", JournalPath: "/tmp/e.jsonl",
		Scenario: ScenarioInfo{
			ScenarioID: "s1-agent-provenance", CaseID: "s1-c1",
			Description:       `<script>alert("x")</script>`,
			InjectedCondition: `"><img src=x onerror=alert(1)>`,
		},
		Events:       sampleEvents(),
		JournalValid: true, JournalHead: strings.Repeat("d", 64),
		Oracle: oracle.Result{Result: oracle.Pass, Summary: "ok"},
	})
	html := renderString(t, r)
	if strings.Contains(html, "<script>alert") || strings.Contains(html, "<img src=x") {
		t.Fatal("untrusted content was not escaped")
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Fatal("expected escaped script content")
	}
}

func TestHTMLReportStatusClasses(t *testing.T) {
	for _, tc := range []struct {
		result string
		class  string
	}{
		{oracle.Pass, "badge pass"},
		{oracle.Fail, "badge fail"},
		{oracle.Unknown, "badge unknown"},
		{oracle.NeedsHumanReview, "badge review"},
	} {
		r := Build(BuildInput{
			RunID: "run-1", Lab: "embedded", JournalPath: "/tmp/e.jsonl",
			Scenario:     ScenarioInfo{ScenarioID: "s", CaseID: "c"},
			Events:       nil,
			JournalValid: true, JournalHead: "x",
			Oracle: oracle.Result{Result: tc.result, Summary: "s"},
		})
		html := renderString(t, r)
		if !strings.Contains(html, tc.class) {
			t.Fatalf("result %s missing class %q", tc.result, tc.class)
		}
	}
}

func TestHTMLReportEmptyStates(t *testing.T) {
	r := Build(BuildInput{
		RunID: "run-empty", Lab: "embedded", JournalPath: "/tmp/e.jsonl",
		Scenario:     ScenarioInfo{ScenarioID: "s", CaseID: "c"},
		Events:       nil,
		JournalValid: false, JournalHead: "",
		Oracle: oracle.Result{Result: oracle.Unknown, Summary: "no evidence"},
	})
	html := renderString(t, r)
	for _, want := range []string{
		"No assertion data recorded",
		"No policy decisions recorded",
		"No proposals recorded",
		"No evidence registrations recorded",
		"No tool calls were executed",
		"No human review request was recorded",
		"No timeline events recorded",
		"badge fail", // journal invalid -> INVALID badge uses fail styling
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("empty-state report missing %q", want)
		}
	}
}

func TestHTMLReportModelAssessmentPresentAndAbsent(t *testing.T) {
	base := BuildInput{
		RunID: "run-1", Lab: "embedded", JournalPath: "/tmp/e.jsonl",
		Scenario:     ScenarioInfo{ScenarioID: "s", CaseID: "c"},
		Events:       sampleEvents(),
		JournalValid: true, JournalHead: "x",
		Oracle: oracle.Result{Result: oracle.Pass, Summary: "ok"},
	}
	absent := renderString(t, Build(base))
	if !strings.Contains(absent, "No model assessment was produced") {
		t.Fatal("absent model assessment note missing")
	}
	withModel := base
	r := Build(withModel)
	r.ModelAssessment = &ModelAssessment{ModelID: "qwen-test", Classification: "BENIGN", EvidenceRefs: []string{"ev-1"}}
	r.ModelHypotheses = []string{"hypothesis one"}
	html := renderString(t, r)
	for _, want := range []string{"qwen-test", "BENIGN", "ev-1", "hypothesis one"} {
		if !strings.Contains(html, want) {
			t.Fatalf("model-present report missing %q", want)
		}
	}
	if strings.Contains(html, "No model assessment was produced") {
		t.Fatal("model note should be hidden when assessment exists")
	}
}

func TestHTMLReportHasNoExternalRuntimeDependencies(t *testing.T) {
	r := Build(BuildInput{
		RunID: "run-1", Lab: "embedded", JournalPath: "/tmp/e.jsonl",
		Scenario:     ScenarioInfo{ScenarioID: "s", CaseID: "c"},
		Events:       sampleEvents(),
		JournalValid: true, JournalHead: "x",
		Oracle: oracle.Result{Result: oracle.Pass, Summary: "ok"},
	})
	html := renderString(t, r)
	for _, banned := range []string{"<script", "src=\"http", "href=\"http", "@import", "url(http"} {
		if strings.Contains(strings.ToLower(html), banned) {
			t.Fatalf("report contains external dependency marker %q", banned)
		}
	}
}
