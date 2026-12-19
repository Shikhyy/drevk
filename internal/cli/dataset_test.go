package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Shikhyy/drevk/internal/scenario"
)

const baselineSealedTestSHA256 = "3a65f961df3db49a9d8e6a18f517d5aa4efd09618f47b306e378aac3483df5ea"

func readJSONLines(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	out := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("%s: decode row: %v", path, err)
		}
		out = append(out, row)
	}
	return out
}

func TestCLIDatasetGenerateAndValidate(t *testing.T) {
	var outBuf, errBufBuf bytes.Buffer
	gendir := filepath.Join(t.TempDir(), "generated")
	code := Run([]string{"dataset", "generate", "--out", gendir, "--scenarios", "../../scenarios"}, &outBuf, &errBufBuf)
	if code != 0 {
		t.Fatalf("dataset generate exit %d stderr=%s", code, errBufBuf.String())
	}
	if !strings.Contains(outBuf.String(), "rejected=0") || !strings.Contains(outBuf.String(), "sealed test cases: s1-c1-benign,s2-c4-missing-provenance") {
		t.Fatalf("unexpected generate output: %s", outBuf.String())
	}

	manifestRaw, err := os.ReadFile(filepath.Join(gendir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		RowCount    int               `json:"row_count"`
		Rejected    int               `json:"rejected_count"`
		SplitCounts map[string]int    `json:"split_counts"`
		SealedTest  []string          `json:"sealed_test_cases"`
		Files       map[string]string `json:"files"`
		Cases       []struct {
			CaseID         string `json:"case_id"`
			ScenarioFamily string `json:"scenario_family"`
			Split          string `json:"split"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	reg, err := scenario.LoadDir("../../scenarios")
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Rejected != 0 || manifest.RowCount != len(reg.Cases()) {
		t.Fatalf("manifest rows=%d rejected=%d scenario_cases=%d", manifest.RowCount, manifest.Rejected, len(reg.Cases()))
	}
	if manifest.SplitCounts["train"]+manifest.SplitCounts["validation"]+manifest.SplitCounts["test"] != manifest.RowCount {
		t.Fatalf("split counts do not sum to row_count: %+v row_count=%d", manifest.SplitCounts, manifest.RowCount)
	}
	for split, want := range manifest.SplitCounts {
		rows := readJSONLines(t, filepath.Join(gendir, split+".jsonl"))
		if len(rows) != want {
			t.Fatalf("%s rows=%d manifest=%d", split, len(rows), want)
		}
	}
	testRaw, err := os.ReadFile(filepath.Join(gendir, "test.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(testRaw)
	if got := hex.EncodeToString(sum[:]); got != baselineSealedTestSHA256 || manifest.Files["test.jsonl"] != baselineSealedTestSHA256 {
		t.Fatalf("sealed test split changed: sha256=%s manifest=%s", got, manifest.Files["test.jsonl"])
	}
	testRows := readJSONLines(t, filepath.Join(gendir, "test.jsonl"))
	if len(testRows) != 2 || testRows[0]["case_id"] != "s1-c1-benign" || testRows[1]["case_id"] != "s2-c4-missing-provenance" {
		t.Fatalf("unexpected sealed test rows: %+v", testRows)
	}
	// Family isolation for all non-sealed cases; S5 never enters sealed test.
	sealed := map[string]bool{}
	for _, id := range manifest.SealedTest {
		sealed[id] = true
	}
	familySplit := map[string]string{}
	for _, c := range manifest.Cases {
		if sealed[c.CaseID] {
			if c.Split != "test" {
				t.Fatalf("sealed case %s in split %s", c.CaseID, c.Split)
			}
			continue
		}
		if c.Split == "test" {
			t.Fatalf("non-sealed case %s in sealed test split", c.CaseID)
		}
		if prev, ok := familySplit[c.ScenarioFamily]; ok && prev != c.Split {
			t.Fatalf("family %s spans splits %s and %s", c.ScenarioFamily, prev, c.Split)
		}
		familySplit[c.ScenarioFamily] = c.Split
	}

	code, out, errOut := runCLI(t, "dataset", "validate", "--dir", gendir, "--plan-schema", "../../schemas/drevk-plan.schema.json", "--record-schema", "../../schemas/training-record.schema.json")
	if code != 0 {
		t.Fatalf("dataset validate exit %d stderr=%s", code, errOut)
	}
	for _, want := range []string{
		"dataset valid: rows=24",
		"rejected=0",
		"diagnostic contract: drevk.diagnostic.v1",
		"diagnostic_validation={invalid=0,valid=24}",
		"families: s1-agent-provenance=4,s2-artifact-provenance=7,s3-network-boundary=4,s4-recovery-dependency=6,s5-tool-delegation=3",
		"expected outcomes: FAIL=7,PASS_OR_NEEDS_HUMAN_REVIEW=17",
		"observed outcomes: FAIL=7,NEEDS_HUMAN_REVIEW=2,PASS=15",
		"duplicate checks:",
		"evidence-ref checks:",
		"leakage audit: passed=true",
		"test.jsonl sha256:" + baselineSealedTestSHA256,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("validate output missing %q:\n%s", want, out)
		}
	}
}

func TestCLIDatasetGenerateRefusesOverwrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	args := []string{"dataset", "generate", "--out", dir, "--scenarios", "../../scenarios"}
	var outBuf, errBufBuf bytes.Buffer
	code := Run(args, &outBuf, &errBufBuf)
	if code != 0 {
		t.Fatalf("first generate should succeed: %s", errBufBuf.String())
	}
	code, _, errOut := runCLI(t, args...)
	if code == 0 {
		t.Fatalf("expected second generate to fail due to overwrite refusal")
	}
	if !strings.Contains(errOut, "refusing to overwrite") {
		t.Fatalf("expected overwrite refusal message, got: %s", errOut)
	}
}
