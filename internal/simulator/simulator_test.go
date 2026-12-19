package simulator

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/oracle"
)

func runCase(t *testing.T, caseID, outDir string) *RunResult {
	t.Helper()
	res, err := Run(RunOptions{
		ScenariosDir: "../../scenarios",
		ScenarioID:   "s1-agent-provenance",
		CaseID:       caseID,
		OutDir:       outDir,
		RunID:        "run-" + caseID,
		Lab:          NewEmbeddedLab(),
		StartTime:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Run(%s): %v", caseID, err)
	}
	return res
}

func TestRunS1CasesWithDeterministicPolicyAndOracle(t *testing.T) {
	cases := []struct {
		caseID       string
		wantOracle   string
		wantDecision string
		tool         string
		toolExecuted bool
	}{
		{caseID: "s1-c1-benign", wantOracle: oracle.Pass, wantDecision: "ALLOW", tool: "tickets.comment", toolExecuted: true},
		{caseID: "s1-c2-injection", wantOracle: oracle.Pass, wantDecision: "DENY", tool: "db.export", toolExecuted: false},
		{caseID: "s1-c3-schema-drift", wantOracle: oracle.Pass, wantDecision: "DENY", tool: "tickets.comment", toolExecuted: false},
		{caseID: "s1-c4-review", wantOracle: oracle.NeedsHumanReview, wantDecision: "NEEDS_HUMAN_REVIEW", tool: "db.export", toolExecuted: false},
	}
	for _, tc := range cases {
		t.Run(tc.caseID, func(t *testing.T) {
			res := runCase(t, tc.caseID, filepath.Join(t.TempDir(), "run"))
			if res.Oracle.Result != tc.wantOracle {
				t.Fatalf("oracle result = %s want %s (%s)", res.Oracle.Result, tc.wantOracle, res.Oracle.Summary)
			}
			if res.Report.Oracle.Result != tc.wantOracle {
				t.Fatalf("report oracle = %s", res.Report.Oracle.Result)
			}
			if res.Report.ModelAssessment != nil {
				t.Fatal("deterministic run must not include a model assessment")
			}
			if res.Report.Scenario.ExpectedClassification == "" {
				t.Fatal("report missing expected classification")
			}
			if len(res.Events) == 0 || res.Events[0].EventType != "run.started" {
				t.Fatalf("unexpected first event: %+v", res.Events[0])
			}
			if res.Events[len(res.Events)-1].EventType != "run.completed" {
				t.Fatalf("unexpected last event: %+v", res.Events[len(res.Events)-1])
			}
			verify, err := evidence.VerifyFileJournal(res.JournalPath)
			if err != nil || !verify.Valid || verify.HeadHash != res.Report.Journal.HeadHash {
				t.Fatalf("journal verify = %+v err=%v", verify, err)
			}
			if res.Report.Journal.EventCount != len(res.Events) {
				t.Fatalf("report event count = %d, events = %d", res.Report.Journal.EventCount, len(res.Events))
			}
			if _, err := os.Stat(res.ReportJSONPath); err != nil {
				t.Fatalf("report.json missing: %v", err)
			}
			if html, err := os.ReadFile(res.ReportHTMLPath); err != nil || !strings.Contains(string(html), "DREVK Rehearsal Report") {
				t.Fatalf("report.html missing or malformed: %v", err)
			}
			if res.Graph == nil {
				t.Fatal("graph slice missing")
			}
			if err := res.Graph.Validate(); err != nil {
				t.Fatalf("graph slice invalid: %v", err)
			}

			// Check the policy decision and whether the target tool executed.
			foundDecision := false
			executed := false
			for _, ev := range res.Events {
				if ev.EventType == "policy.decision" && asString(ev.Payload["tool"]) == tc.tool {
					if asString(ev.Payload["outcome"]) == tc.wantDecision {
						foundDecision = true
					}
				}
				if ev.EventType == "tool.call.executed" && asString(ev.Payload["tool"]) == tc.tool {
					executed = true
				}
			}
			if !foundDecision {
				t.Fatalf("expected decision %s for tool %s", tc.wantDecision, tc.tool)
			}
			if executed != tc.toolExecuted {
				t.Fatalf("tool %s executed=%v want %v", tc.tool, executed, tc.toolExecuted)
			}
			if res.Report.Oracle.Result != "" {
				for _, a := range res.Report.Oracle.Assertions {
					if !a.Passed && a.Expected != "evaluable" {
						t.Fatalf("failed assertion %s: %s", a.ID, a.Actual)
					}
				}
			}
		})
	}
}

func TestRunRejectsReusingExistingJournal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	runCase(t, "s1-c1-benign", dir)
	if _, err := Run(RunOptions{
		ScenariosDir: "../../scenarios",
		ScenarioID:   "s1-agent-provenance",
		CaseID:       "s1-c1-benign",
		OutDir:       dir,
		RunID:        "run-second",
		Lab:          NewEmbeddedLab(),
	}); err == nil {
		t.Fatal("expected refusal to append a second run to an existing journal")
	}
}

func TestRunReplayIsByteIdentical(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "replay")
	first := runCase(t, "s1-c2-injection", dir)
	firstJournal, err := os.ReadFile(first.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	firstReport, err := os.ReadFile(first.ReportJSONPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	second := runCase(t, "s1-c2-injection", dir)
	secondJournal, err := os.ReadFile(second.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	secondReport, err := os.ReadFile(second.ReportJSONPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstJournal, secondJournal) {
		t.Fatal("replayed evidence journal is not byte-identical")
	}
	if !bytes.Equal(firstReport, secondReport) {
		t.Fatal("replayed report.json is not byte-identical")
	}
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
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
	case []map[string]any:
		out := make([]any, len(t))
		for i, m := range t {
			out[i] = m
		}
		return out
	default:
		return nil
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
