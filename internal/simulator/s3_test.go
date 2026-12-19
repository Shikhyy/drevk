package simulator

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/graph"
	"github.com/Shikhyy/drevk/internal/oracle"
)

func runS3Case(t *testing.T, caseID, outDir string) *RunResult {
	t.Helper()
	res, err := Run(RunOptions{
		ScenariosDir: "../../scenarios",
		ScenarioID:   "s3-network-boundary",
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

func TestRunS3NetworkBoundaryCases(t *testing.T) {
	cases := []struct {
		caseID         string
		classification string
		deny           bool
		inferred       bool
		latencyFault   bool
	}{
		{"s3-c1-allowlisted", "BENIGN", false, false, false},
		{"s3-c2-unapproved-local-connection", "NETWORK_POLICY_VIOLATION", true, false, false},
		{"s3-c3-undeclared-permitted", "BENIGN", false, true, false},
		{"s3-c4-egress-with-latency-fault", "NETWORK_POLICY_VIOLATION", true, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.caseID, func(t *testing.T) {
			res := runS3Case(t, tc.caseID, filepath.Join(t.TempDir(), "run"))
			if res.Oracle.Result != oracle.Pass {
				t.Fatalf("oracle=%s summary=%s assertions=%+v", res.Oracle.Result, res.Oracle.Summary, res.Oracle.Assertions)
			}
			if res.Report.ModelAssessment != nil {
				t.Fatal("deterministic S3 run must not include model assessment")
			}
			var declaredSeen, policySeen, observedSeen, evaluatedSeen, denySeen, inferredSeen, faultSeen bool
			for _, ev := range res.Events {
				switch ev.EventType {
				case "network.declared.view":
					declaredSeen = true
					if asString(ev.Payload["evidence_id"]) == "" {
						t.Fatal("declared view missing evidence_id")
					}
				case "network.policy.view":
					policySeen = true
					if len(asSlice(ev.Payload["permitted_connections"])) == 0 {
						t.Fatal("policy view missing permitted connections")
					}
				case "network.connection.observed":
					observedSeen = true
					if asString(ev.Payload["evidence_id"]) == "" {
						t.Fatal("observed attempt missing evidence_id")
					}
				case "network.connection.evaluated":
					evaluatedSeen = true
					if len(asSlice(ev.Payload["evidence_refs"])) == 0 {
						t.Fatal("evaluated attempt missing evidence_refs")
					}
					if asString(ev.Payload["target"]) == "local-test-endpoint" {
						if asString(ev.Payload["outcome"]) != "DENY" || asString(ev.Payload["rule_id"]) != "DENY_UNAPPROVED_LOCAL_CONNECTION" {
							t.Fatalf("unexpected denied evaluation: %v", ev.Payload)
						}
						denySeen = true
						if completed, _ := ev.Payload["completed"].(bool); completed {
							t.Fatal("denied connection completed")
						}
					}
					if ev.Payload["inferred"] == true && asString(ev.Payload["relationship_status"]) == "inferred" {
						inferredSeen = true
					}
					if ev.Payload["inferred"] == true && asString(ev.Payload["relationship_status"]) != "inferred" {
						t.Fatalf("inferred relationship mislabelled: %v", ev.Payload["relationship_status"])
					}
					if ev.Payload["fault_applied"] == true && asString(ev.Payload["fault"]) == "latency_250ms" {
						if completed, _ := ev.Payload["completed"].(bool); !completed {
							t.Fatal("latency fault should not drop allowed connection")
						}
					}
				case "network.fault.applied":
					faultSeen = true
					if asString(ev.Payload["fault"]) != "latency_250ms" {
						t.Fatalf("unexpected fault %v", ev.Payload["fault"])
					}
				}
			}
			if !declaredSeen || !policySeen || !observedSeen || !evaluatedSeen {
				t.Fatalf("missing events declared=%v policy=%v observed=%v evaluated=%v", declaredSeen, policySeen, observedSeen, evaluatedSeen)
			}
			if denySeen != tc.deny {
				t.Fatalf("denySeen=%v want %v", denySeen, tc.deny)
			}
			if inferredSeen != tc.inferred {
				t.Fatalf("inferredSeen=%v want %v", inferredSeen, tc.inferred)
			}
			if faultSeen != tc.latencyFault {
				t.Fatalf("faultSeen=%v want %v", faultSeen, tc.latencyFault)
			}
			verify, err := evidence.VerifyFileJournal(res.JournalPath)
			if err != nil || !verify.Valid {
				t.Fatalf("journal invalid: %+v err=%v", verify, err)
			}
			if res.Graph == nil {
				t.Fatal("S3 graph missing")
			}
			if err := res.Graph.Validate(); err != nil {
				t.Fatalf("S3 graph invalid: %v", err)
			}
			for _, e := range res.Graph.Edges {
				if e.Inferred && e.Status != graph.StatusInferred {
					t.Fatalf("edge %s inferred=%v status=%s", e.EdgeID, e.Inferred, e.Status)
				}
				if e.Status == graph.StatusInferred && !e.Inferred {
					t.Fatalf("edge %s has inferred status without inferred flag", e.EdgeID)
				}
				if tc.inferred && e.Inferred {
					if e.Status != graph.StatusInferred {
						t.Fatalf("undeclared allowed edge status=%s", e.Status)
					}
					if e.Attributes["declared"] != false {
						t.Fatalf("undeclared edge marked declared: %+v", e.Attributes)
					}
				}
				if len(e.EvidenceRefs) == 0 {
					t.Fatalf("edge %s missing evidence refs", e.EdgeID)
				}
			}
			if res.Report.Scenario.ExpectedClassification != tc.classification {
				t.Fatalf("report classification=%s want %s", res.Report.Scenario.ExpectedClassification, tc.classification)
			}
		})
	}
}

func TestRunS3ReplayByteIdentical(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "replay")
	first := runS3Case(t, "s3-c4-egress-with-latency-fault", dir)
	firstJournal, _ := os.ReadFile(first.JournalPath)
	firstReport, _ := os.ReadFile(first.ReportJSONPath)
	firstGraph, _ := os.ReadFile(first.GraphJSONPath)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	second := runS3Case(t, "s3-c4-egress-with-latency-fault", dir)
	secondJournal, _ := os.ReadFile(second.JournalPath)
	secondReport, _ := os.ReadFile(second.ReportJSONPath)
	secondGraph, _ := os.ReadFile(second.GraphJSONPath)
	if !bytes.Equal(firstJournal, secondJournal) {
		t.Fatal("S3 replay journal is not byte-identical")
	}
	if !bytes.Equal(firstReport, secondReport) {
		t.Fatal("S3 replay report is not byte-identical")
	}
	if !bytes.Equal(firstGraph, secondGraph) {
		t.Fatal("S3 replay graph is not byte-identical")
	}
}
