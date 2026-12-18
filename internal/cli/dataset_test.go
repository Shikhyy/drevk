package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIDatasetGenerateAndValidate(t *testing.T) {
	var outBuf, errBufBuf bytes.Buffer
	gendir := filepath.Join(t.TempDir(), "generated")
	code := Run([]string{"dataset", "generate", "--out", gendir, "--scenarios", "../../scenarios"}, &outBuf, &errBufBuf)
	if code != 0 {
		t.Fatalf("dataset generate exit %d stderr=%s", code, errBufBuf.String())
	}
	if !strings.Contains(outBuf.String(), "rows=17") {
		t.Fatalf("unexpected generate output: %s", outBuf.String())
	}

	code, out, errOut := runCLI(t, "dataset", "validate", "--dir", gendir, "--plan-schema", "../../schemas/drevk-plan.schema.json", "--record-schema", "../../schemas/training-record.schema.json")
	if code != 0 {
		t.Fatalf("dataset validate exit %d stderr=%s", code, errOut)
	}
	if !strings.Contains(out, "dataset valid") || !strings.Contains(out, "leakage audit: passed=true") {
		t.Fatalf("unexpected validate output: %s", out)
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
