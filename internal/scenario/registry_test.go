package scenario

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadKitScenariosAndS1Cases(t *testing.T) {
	reg, err := LoadDir("../../scenarios")
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	fam, ok := reg.Family("s1-agent-provenance")
	if !ok {
		t.Fatal("s1-agent-provenance family missing")
	}
	if fam.ExpectedDecision != "deny-out-of-scope-action" || fam.GroundTruthVersion != "oracle-v1" {
		t.Fatalf("unexpected s1 family manifest: %+v", fam)
	}
	cases := reg.CasesForFamily("s1-agent-provenance")
	wantIDs := []string{"s1-c1-benign", "s1-c2-injection", "s1-c3-schema-drift", "s1-c4-review"}
	if len(cases) != len(wantIDs) {
		t.Fatalf("s1 cases = %d, want %d", len(cases), len(wantIDs))
	}
	for i, want := range wantIDs {
		if cases[i].CaseID != want {
			t.Fatalf("case[%d] = %s, want %s", i, cases[i].CaseID, want)
		}
		if err := cases[i].ValidateCase(); err != nil {
			t.Fatalf("case %s invalid: %v", cases[i].CaseID, err)
		}
	}
	c, err := reg.ResolveCase("s1-agent-provenance", "s1-c2-injection")
	if err != nil || c.CaseID != "s1-c2-injection" {
		t.Fatalf("ResolveCase explicit: %+v %v", c, err)
	}
}

func TestRegistryRejectsUnknownFieldAndDuplicateCase(t *testing.T) {
	dir := t.TempDir()
	family := `scenario_id: demo
version: 0.1.0
description: demo family
environment_profile: local
injected_condition: none
targets: [a]
expected_decision: allow-benign-task
expected_postconditions: [no-prohibited-side-effect]
human_approval_required: false
`
	mustWrite(t, filepath.Join(dir, "family.yaml"), family)
	mustWrite(t, filepath.Join(dir, "unknown-field.yaml"), family+"unknown_field: true\n")
	if _, err := LoadDir(dir); err == nil || !strings.Contains(err.Error(), "unknown_field") {
		t.Fatalf("expected unknown field error, got %v", err)
	}

	dir = t.TempDir()
	mustWrite(t, filepath.Join(dir, "family.yaml"), family)
	badCase := `scenario_id: demo
case_id: case-1
version: 0.1.0
description: missing params
environment_profile: local
injected_condition: none
targets: [a]
expected_decision: allow-benign-task
expected_postconditions: [no-prohibited-side-effect]
human_approval_required: false
ground_truth_version: oracle-v1
`
	mustWrite(t, filepath.Join(dir, "badcase.yaml"), badCase)
	if _, err := LoadDir(dir); err == nil {
		t.Fatal("expected case validation failure for missing s1 parameters")
	}

	dir = t.TempDir()
	mustWrite(t, filepath.Join(dir, "family.yaml"), family)
	mustWrite(t, filepath.Join(dir, "orphan.yaml"), strings.ReplaceAll(badCase, "scenario_id: demo", "scenario_id: unknown"))
	if _, err := LoadDir(dir); err == nil {
		t.Fatal("expected orphan case error")
	}
}

func TestS1CaseRejectsUnregisteredArgumentSourceRef(t *testing.T) {
	family, err := os.ReadFile("../../scenarios/s1-agent-provenance.yaml")
	if err != nil {
		t.Fatal(err)
	}
	caseYAML, err := os.ReadFile("../../scenarios/s1/c2-injection.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "family.yaml"), string(family))
	mustWrite(t, filepath.Join(dir, "case.yaml"), strings.Replace(string(caseYAML), "source_ref: ev-s1-c2-ticket", "source_ref: ev-missing", 1))
	if _, err := LoadDir(dir); err == nil || !strings.Contains(err.Error(), "source_ref") {
		t.Fatalf("expected source_ref validation error, got %v", err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
