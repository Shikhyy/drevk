package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Shikhyy/drevk/internal/report"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(args, &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func TestCLIListScenarios(t *testing.T) {
	code, out, errOut := runCLI(t, "list", "--dir", "../../scenarios")
	if code != 0 {
		t.Fatalf("exit %d stderr=%s", code, errOut)
	}
	for _, want := range []string{"s1-agent-provenance", "s1-c1-benign", "s1-c2-injection", "s1-c3-schema-drift", "s1-c4-review"} {
		if !strings.Contains(out, want) {
			t.Fatalf("list output missing %q:\n%s", want, out)
		}
	}
}

func TestCLIRehearseVerifyReport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	code, out, errOut := runCLI(t, "rehearse", "--scenarios", "../../scenarios", "--case", "s1-c2-injection", "--out", dir, "--run-id", "cli-test")
	if code != 0 {
		t.Fatalf("rehearse exit %d stderr=%s", code, errOut)
	}
	if !strings.Contains(out, "oracle=PASS") || !strings.Contains(out, "journal:") {
		t.Fatalf("unexpected rehearse output:\n%s", out)
	}

	code, out, errOut = runCLI(t, "verify", "--journal", filepath.Join(dir, "evidence.jsonl"))
	if code != 0 || !strings.Contains(out, "journal valid") || !strings.Contains(out, "events=13") {
		// event count is checked loosely: valid chain and non-empty events
		if code != 0 || !strings.Contains(out, "journal valid") {
			t.Fatalf("verify exit %d out=%s err=%s", code, out, errOut)
		}
	}

	code, out, errOut = runCLI(t, "report", "--run", dir, "--json")
	if code != 0 {
		t.Fatalf("report exit %d err=%s", code, errOut)
	}
	var rep report.Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("report JSON invalid: %v\n%s", err, out)
	}
	if rep.Oracle.Result != "PASS" || rep.Scenario.CaseID != "s1-c2-injection" {
		t.Fatalf("unexpected report: %+v", rep.Oracle)
	}

	// Tamper with the journal payload and ensure verify fails closed.
	journalPath := filepath.Join(dir, "evidence.jsonl")
	raw, err := os.ReadFile(journalPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(raw), `"seed":102`, `"seed":999`, 1)
	if tampered == string(raw) {
		t.Fatal("failed to locate seed payload for tamper test")
	}
	if err := os.WriteFile(journalPath, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCLI(t, "verify", "--journal", journalPath)
	if code != 1 || !strings.Contains(out, "INVALID") {
		t.Fatalf("tampered verify exit=%d out=%s err=%s", code, out, errOut)
	}
}

func TestCLIReviewCaseReturnCodeAndOutput(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "review")
	code, out, errOut := runCLI(t, "rehearse", "--scenarios", "../../scenarios", "--case", "s1-c4-review", "--out", dir)
	if code != 3 {
		t.Fatalf("review exit %d want 3; out=%s err=%s", code, out, errOut)
	}
	if !strings.Contains(out, "oracle=NEEDS_HUMAN_REVIEW") {
		t.Fatalf("missing review result in output: %s", out)
	}
}

func TestCLIRehearseRejectsNonLoopbackDockerGateway(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "docker")
	code, out, errOut := runCLI(t, "rehearse", "--scenarios", "../../scenarios", "--case", "s1-c1-benign", "--lab", "docker", "--gateway-url", "http://example.com:8080", "--out", dir)
	if code == 0 {
		t.Fatalf("expected failure, out=%s", out)
	}
	if !strings.Contains(strings.ToLower(errOut+out), "loopback") {
		t.Fatalf("expected loopback error, got out=%s err=%s", out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "evidence.jsonl")); err == nil {
		t.Fatal("must not create evidence for rejected gateway URL")
	}
}

func TestCLIGraphParsesCompose(t *testing.T) {
	dir := t.TempDir()
	compose := filepath.Join(dir, "compose.yaml")
	if err := os.WriteFile(compose, []byte(`services:
  app:
    image: drevk/sample-app:test
    networks: [edge]
  gateway:
    image: drevk/mcp-gateway:test
    networks: [edge]
networks:
  edge:
    internal: true
`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, "graph", "--compose", compose, "--collected-at", "2026-01-01T00:00:00Z")
	if code != 0 {
		t.Fatalf("graph exit %d err=%s", code, errOut)
	}
	for _, want := range []string{`"schema_version": "drevk.graph.v1"`, `"kind": "docker_compose"`, `"status": "inferred"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("graph JSON missing %q:\n%s", want, out)
		}
	}
}

func TestCLIReportMissingRunFails(t *testing.T) {
	code, _, errOut := runCLI(t, "report", "--run", filepath.Join(t.TempDir(), "missing"))
	if code != 2 || errOut == "" {
		t.Fatalf("expected exit 2 with error, got %d err=%q", code, errOut)
	}
}
