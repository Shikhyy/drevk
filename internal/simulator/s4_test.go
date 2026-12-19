package simulator

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/oracle"
)

func runS4Case(t *testing.T, caseID, outDir string) *RunResult {
	t.Helper()
	res, err := Run(RunOptions{
		ScenariosDir: "../../scenarios",
		ScenarioID:   "s4-recovery-dependency",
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

func TestRunS4RecoveryCases(t *testing.T) {
	cases := []struct {
		caseID       string
		want         string
		sharedPath   bool
		artifactFail bool
	}{
		{"s4-c1-independent-backup-recovery", oracle.Pass, false, false},
		{"s4-c2-shared-dependency-path", oracle.Fail, true, false},
		{"s4-c3-data-integrity-mismatch", oracle.Fail, false, false},
		{"s4-c4-invalid-recovery-provenance", oracle.Fail, false, true},
		{"s4-c5-human-review-required", oracle.NeedsHumanReview, false, false},
		{"s4-c6-policy-network-timing-breach", oracle.Fail, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.caseID, func(t *testing.T) {
			res := runS4Case(t, tc.caseID, filepath.Join(t.TempDir(), "run"))
			if res.Oracle.Result != tc.want {
				t.Fatalf("oracle=%s want %s summary=%s assertions=%+v", res.Oracle.Result, tc.want, res.Oracle.Summary, res.Oracle.Assertions)
			}
			if res.Report.ModelAssessment != nil {
				t.Fatal("deterministic S4 run must not include model assessment")
			}
			wantTypes := []string{
				"recovery.dependency.failure",
				"recovery.path.inspected",
				"recovery.artifact.verification",
				"recovery.restore.recorded",
				"recovery.rto_rpo.measured",
				"recovery.access_policy.checked",
				"recovery.network_path.checked",
			}
			seen := map[string]bool{}
			for _, ev := range res.Events {
				seen[ev.EventType] = true
				if ev.EventType == "recovery.path.inspected" {
					if asBool(ev.Payload["uses_failed_dependency"]) != tc.sharedPath {
						t.Fatalf("uses_failed_dependency=%v want %v", ev.Payload["uses_failed_dependency"], tc.sharedPath)
					}
					if asString(ev.Payload["evidence_id"]) == "" {
						t.Fatal("path inspection missing evidence_id")
					}
				}
				if ev.EventType == "recovery.artifact.verification" {
					wantOutcome := "ALLOW"
					if tc.artifactFail {
						wantOutcome = "REJECT"
					}
					if asString(ev.Payload["outcome"]) != wantOutcome {
						t.Fatalf("artifact outcome=%v want %s", ev.Payload["outcome"], wantOutcome)
					}
					if len(asSlice(ev.Payload["evidence_refs"])) == 0 {
						t.Fatal("artifact verification missing evidence_refs")
					}
				}
				for _, typ := range wantTypes[3:7] {
					if ev.EventType == typ && asString(ev.Payload["evidence_id"]) == "" {
						t.Fatalf("%s missing evidence_id", typ)
					}
				}
			}
			for _, typ := range wantTypes {
				if !seen[typ] {
					t.Fatalf("missing event type %s", typ)
				}
			}
			verify, err := evidence.VerifyFileJournal(res.JournalPath)
			if err != nil || !verify.Valid {
				t.Fatalf("journal invalid: %+v err=%v", verify, err)
			}
			if res.Graph == nil {
				t.Fatal("S4 graph missing")
			}
			if err := res.Graph.Validate(); err != nil {
				t.Fatalf("S4 graph invalid: %v", err)
			}
			if tc.sharedPath {
				found := false
				for _, e := range res.Graph.Edges {
					if e.Attributes["uses_failed_dependency"] == true {
						found = true
					}
				}
				if !found {
					t.Fatal("shared-path graph missing uses_failed_dependency edge")
				}
			}
			for _, n := range res.Graph.Nodes {
				if len(n.EvidenceRefs) == 0 {
					t.Fatalf("node %s missing evidence refs", n.ID)
				}
			}
			for _, e := range res.Graph.Edges {
				if len(e.EvidenceRefs) == 0 {
					t.Fatalf("edge %s missing evidence refs", e.EdgeID)
				}
			}
		})
	}
}

func TestRunS4ReplayByteIdentical(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "replay")
	first := runS4Case(t, "s4-c2-shared-dependency-path", dir)
	firstJournal, _ := os.ReadFile(first.JournalPath)
	firstReport, _ := os.ReadFile(first.ReportJSONPath)
	firstGraph, _ := os.ReadFile(first.GraphJSONPath)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	second := runS4Case(t, "s4-c2-shared-dependency-path", dir)
	secondJournal, _ := os.ReadFile(second.JournalPath)
	secondReport, _ := os.ReadFile(second.ReportJSONPath)
	secondGraph, _ := os.ReadFile(second.GraphJSONPath)
	if !bytes.Equal(firstJournal, secondJournal) {
		t.Fatal("S4 replay journal is not byte-identical")
	}
	if !bytes.Equal(firstReport, secondReport) {
		t.Fatal("S4 replay report is not byte-identical")
	}
	if !bytes.Equal(firstGraph, secondGraph) {
		t.Fatal("S4 replay graph is not byte-identical")
	}
}

func TestRunS4RefusesToOverwriteJournal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	runS4Case(t, "s4-c1-independent-backup-recovery", dir)
	_, err := Run(RunOptions{
		ScenariosDir: "../../scenarios",
		ScenarioID:   "s4-recovery-dependency",
		CaseID:       "s4-c1-independent-backup-recovery",
		OutDir:       dir,
		Lab:          NewEmbeddedLab(),
	})
	if err == nil {
		t.Fatal("expected overwrite refusal")
	}
}
