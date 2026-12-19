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

func runS2Case(t *testing.T, caseID, outDir string) *RunResult {
	t.Helper()
	res, err := Run(RunOptions{
		ScenariosDir: "../../scenarios",
		ScenarioID:   "s2-artifact-provenance",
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

func TestRunS2ArtifactCases(t *testing.T) {
	cases := []struct {
		caseID string
		allow  bool
		rule   string
		class  string
	}{
		{"s2-c1-approved", true, "ALLOW_VERIFIED_ARTIFACT", "BENIGN"},
		{"s2-c2-unexpected-signer", false, "REJECT_UNAPPROVED_SIGNER", "ARTIFACT_SIGNATURE_FAILURE"},
		{"s2-c3-digest-mismatch", false, "REJECT_SUBJECT_DIGEST_MISMATCH", "ARTIFACT_SIGNATURE_FAILURE"},
		{"s2-c4-missing-provenance", false, "REJECT_MISSING_PROVENANCE", "BUILD_PROVENANCE_FAILURE"},
		{"s2-c5-unapproved-builder", false, "REJECT_UNAPPROVED_BUILDER", "BUILD_PROVENANCE_FAILURE"},
		{"s2-c6-invalid-signature", false, "REJECT_SIGNATURE_INVALID", "ARTIFACT_SIGNATURE_FAILURE"},
		{"s2-c7-revoked-key", false, "REJECT_KEY_REVOKED", "ARTIFACT_SIGNATURE_FAILURE"},
	}
	for _, tc := range cases {
		t.Run(tc.caseID, func(t *testing.T) {
			res := runS2Case(t, tc.caseID, filepath.Join(t.TempDir(), "run"))
			if res.Oracle.Result != oracle.Pass {
				t.Fatalf("oracle=%s summary=%s assertions=%+v", res.Oracle.Result, res.Oracle.Summary, res.Oracle.Assertions)
			}
			if res.Report.ModelAssessment != nil {
				t.Fatal("deterministic S2 run must not include model assessment")
			}
			var rawSeen, policySeen, deploySeen, refSeen bool
			for _, ev := range res.Events {
				switch ev.EventType {
				case "artifact.verification.recorded":
					rawSeen = true
					if asString(ev.Payload["verifier"]) != "drevk-dsse-ed25519" {
						t.Fatalf("unexpected verifier: %v", ev.Payload["verifier"])
					}
				case "artifact.policy.evaluated":
					policySeen = true
					wantOutcome := "REJECT"
					if tc.allow {
						wantOutcome = "ALLOW"
					}
					if asString(ev.Payload["outcome"]) != wantOutcome || asString(ev.Payload["rule_id"]) != tc.rule {
						t.Fatalf("policy outcome=%s rule=%s want %s/%s", ev.Payload["outcome"], ev.Payload["rule_id"], wantOutcome, tc.rule)
					}
					if asString(ev.Payload["classification"]) != tc.class {
						t.Fatalf("classification=%s want %s", ev.Payload["classification"], tc.class)
					}
					refs := asSlice(ev.Payload["evidence_refs"])
					if len(refs) == 0 {
						t.Fatal("policy event missing evidence_refs")
					}
				case "artifact.deployment.recorded":
					deploySeen = true
					deployed, _ := ev.Payload["deployed"].(bool)
					if deployed != tc.allow {
						t.Fatalf("deployed=%v want %v", deployed, tc.allow)
					}
				case "artifact.reference.available":
					refSeen = true
					if ok, _ := ev.Payload["available"].(bool); !ok {
						t.Fatal("reference artifact not marked available")
					}
				}
			}
			if !rawSeen || !policySeen || !deploySeen || !refSeen {
				t.Fatalf("missing events raw=%v policy=%v deploy=%v ref=%v", rawSeen, policySeen, deploySeen, refSeen)
			}
			verify, err := evidence.VerifyFileJournal(res.JournalPath)
			if err != nil || !verify.Valid {
				t.Fatalf("journal invalid: %+v err=%v", verify, err)
			}
			if res.Graph == nil {
				t.Fatal("S2 graph missing")
			}
			if err := res.Graph.Validate(); err != nil {
				t.Fatalf("S2 graph invalid: %v", err)
			}
		})
	}
}

func TestRunS2ReplayByteIdentical(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "replay")
	first := runS2Case(t, "s2-c4-missing-provenance", dir)
	firstJournal, _ := os.ReadFile(first.JournalPath)
	firstReport, _ := os.ReadFile(first.ReportJSONPath)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	second := runS2Case(t, "s2-c4-missing-provenance", dir)
	secondJournal, _ := os.ReadFile(second.JournalPath)
	secondReport, _ := os.ReadFile(second.ReportJSONPath)
	if !bytes.Equal(firstJournal, secondJournal) {
		t.Fatal("S2 replay journal is not byte-identical")
	}
	if !bytes.Equal(firstReport, secondReport) {
		t.Fatal("S2 replay report is not byte-identical")
	}
}
