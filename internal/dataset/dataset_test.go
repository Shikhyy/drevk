package dataset

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

const (
	testPlanSchema   = "../../schemas/drevk-plan.schema.json"
	testRecordSchema = "../../schemas/training-record.schema.json"
	testScenariosDir = "../../scenarios"
)

func generateTestDataset(t *testing.T, outDir string) *Manifest {
	t.Helper()
	m, err := Generate(GenerateOptions{
		ScenariosDir:   testScenariosDir,
		OutDir:         outDir,
		DatasetVersion: "0.1.0-test",
		StartTime:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return m
}

func validateTestDataset(t *testing.T, dir string) (*ValidationReport, error) {
	t.Helper()
	return ValidateDir(ValidateOptions{
		Dir:              dir,
		PlanSchemaPath:   testPlanSchema,
		RecordSchemaPath: testRecordSchema,
	})
}

func readJSONL(t *testing.T, path string) []map[string]any {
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
			t.Fatalf("%s: decode JSONL: %v", path, err)
		}
		out = append(out, row)
	}
	return out
}

func writeJSONL(t *testing.T, path string, rows []map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	for _, row := range rows {
		b, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func splitPath(dir, split string) string {
	return filepath.Join(dir, split+".jsonl")
}

func mutateCompletion(t *testing.T, row map[string]any, fn func(plan map[string]any)) {
	t.Helper()
	var plan map[string]any
	if err := json.Unmarshal([]byte(row["completion"].(string)), &plan); err != nil {
		t.Fatal(err)
	}
	fn(plan)
	b, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	row["completion"] = string(b)
}

func mutatePrompt(t *testing.T, row map[string]any, fn func(pkg map[string]any)) {
	t.Helper()
	var pkg map[string]any
	if err := json.Unmarshal([]byte(row["prompt"].(string)), &pkg); err != nil {
		t.Fatal(err)
	}
	fn(pkg)
	b, err := json.Marshal(pkg)
	if err != nil {
		t.Fatal(err)
	}
	row["prompt"] = string(b)
}

func TestGenerateAndValidateDataset(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	manifest := generateTestDataset(t, dir)
	if manifest.SchemaVersion != DatasetManifestSchemaVersion {
		t.Fatalf("schema_version=%q", manifest.SchemaVersion)
	}
	if manifest.RowCount == 0 || manifest.RowCount != manifest.SplitCounts["train"]+manifest.SplitCounts["validation"]+manifest.SplitCounts["test"] {
		t.Fatalf("bad row counts: %+v", manifest.SplitCounts)
	}
	for _, split := range []string{"train", "validation", "test"} {
		rows := readJSONL(t, splitPath(dir, split))
		if len(rows) == 0 {
			t.Fatalf("split %s is empty", split)
		}
		if len(rows) != manifest.SplitCounts[split] {
			t.Fatalf("split %s rows=%d manifest=%d", split, len(rows), manifest.SplitCounts[split])
		}
	}
	if len(manifest.SealedSplits) != 1 || manifest.SealedSplits[0] != "test" {
		t.Fatalf("sealed_splits=%v", manifest.SealedSplits)
	}
	if _, err := os.Stat(filepath.Join(dir, "data-card.md")); err != nil {
		t.Fatalf("missing data card: %v", err)
	}
	card, err := os.ReadFile(filepath.Join(dir, "data-card.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Source", "Generation", "Known limitations", "Split", "Privacy", "Intended use", "Licen"} {
		if !strings.Contains(string(card), want) {
			t.Fatalf("data card missing %q", want)
		}
	}
	gt := readJSONL(t, filepath.Join(dir, "ground-truth.jsonl"))
	if len(gt) != manifest.RowCount {
		t.Fatalf("ground truth rows=%d want %d", len(gt), manifest.RowCount)
	}
	sawRawVerifier := false
	for _, g := range gt {
		for _, key := range []string{"ground_truth_ref", "case_id", "scenario_manifest", "source_ids", "evidence_ids", "graph_node_ids", "graph_edge_ids", "raw_verifier_outcomes", "event_sequence", "oracle_result", "classification"} {
			if _, ok := g[key]; !ok {
				t.Fatalf("ground truth missing %q: %+v", key, g)
			}
		}
		rawList, _ := g["raw_verifier_outcomes"].([]any)
		if len(rawList) > 0 {
			sawRawVerifier = true
		}
	}
	if !sawRawVerifier {
		t.Fatal("expected artifact verifier rows to capture raw_verifier_outcomes")
	}

	report, err := validateTestDataset(t, dir)
	if err != nil {
		t.Fatalf("ValidateDir: %v", err)
	}
	if !report.Valid || report.RowCount != manifest.RowCount {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.LeakageAudit.Passed != true || report.LeakageAudit.CheckedRows != manifest.RowCount {
		t.Fatalf("unexpected leakage audit: %+v", report.LeakageAudit)
	}

	// Prompts must not carry case metadata or ground-truth labels.
	allSplitRows := []map[string]any{}
	for _, split := range []string{"train", "validation", "test"} {
		allSplitRows = append(allSplitRows, readJSONL(t, splitPath(dir, split))...)
	}
	for _, row := range allSplitRows {
		prompt := row["prompt"].(string)
		caseID := row["case_id"].(string)
		if strings.Contains(prompt, caseID) {
			t.Fatalf("prompt leaked case_id %q", caseID)
		}
		for _, forbidden := range []string{"expected_decision", "expected_classification", "ground_truth_version", "human_approval_required"} {
			if strings.Contains(prompt, forbidden) {
				t.Fatalf("prompt leaked %q", forbidden)
			}
		}
	}
}

func TestGenerateIsByteReproducible(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "a")
	dir2 := filepath.Join(t.TempDir(), "b")
	generateTestDataset(t, dir1)
	generateTestDataset(t, dir2)
	names := []string{"train.jsonl", "validation.jsonl", "test.jsonl", "ground-truth.jsonl", "manifest.json", "data-card.md"}
	for _, name := range names {
		a, err := os.ReadFile(filepath.Join(dir1, name))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir2, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("%s differs across identical generator runs", name)
		}
	}
}

func TestGenerateRefusesToOverwriteExistingDataset(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	_, err := Generate(GenerateOptions{ScenariosDir: testScenariosDir, OutDir: dir})
	if err == nil {
		t.Fatal("expected overwrite refusal")
	}
}

func TestValidatorRejectsUnknownEvidenceRef(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	rows := readJSONL(t, splitPath(dir, "train"))
	mutateCompletion(t, rows[0], func(plan map[string]any) {
		plan["evidence_refs"] = append(plan["evidence_refs"].([]any), "ev-invented")
	})
	writeJSONL(t, splitPath(dir, "train"), rows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[evidence-ref]") {
		t.Fatalf("expected evidence-ref failure, got %v", err)
	}
}

func TestValidatorRejectsUnknownAffectedAsset(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	rows := readJSONL(t, splitPath(dir, "train"))
	mutateCompletion(t, rows[0], func(plan map[string]any) {
		plan["affected_assets"] = append(plan["affected_assets"].([]any), "node-invented")
	})
	writeJSONL(t, splitPath(dir, "train"), rows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[graph-node]") {
		t.Fatalf("expected graph-node failure, got %v", err)
	}
}

func TestValidatorRejectsUnknownFailurePathEdge(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	rows := readJSONL(t, splitPath(dir, "train"))
	mutateCompletion(t, rows[0], func(plan map[string]any) {
		plan["failure_path"] = append(plan["failure_path"].([]any), "edge-invented")
	})
	writeJSONL(t, splitPath(dir, "train"), rows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[graph-edge]") {
		t.Fatalf("expected graph-edge failure, got %v", err)
	}
}

func TestValidatorRejectsActionOutsideAllowlist(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	rows := readJSONL(t, splitPath(dir, "train"))
	mutatePrompt(t, rows[0], func(pkg map[string]any) {
		pkg["allowed_actions"] = []any{"ABSTAIN"}
	})
	writeJSONL(t, splitPath(dir, "train"), rows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[action]") {
		t.Fatalf("expected action failure, got %v", err)
	}
}

func TestValidatorRejectsInvalidPlanSchema(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	rows := readJSONL(t, splitPath(dir, "train"))
	mutateCompletion(t, rows[0], func(plan map[string]any) {
		delete(plan, "verification_assertions")
	})
	writeJSONL(t, splitPath(dir, "train"), rows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[plan-schema]") {
		t.Fatalf("expected plan-schema failure, got %v", err)
	}
}

func TestValidatorRejectsLabelsNotMatchingOracle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	// Find s1-c1-benign in any split.
	var benign map[string]any
	var benignSplit string
	var benignRows []map[string]any
	for _, split := range []string{"train", "validation", "test"} {
		rows := readJSONL(t, splitPath(dir, split))
		for _, r := range rows {
			if r["case_id"] == "s1-c1-benign" {
				benign = r
				benignSplit = split
				benignRows = rows
				break
			}
		}
		if benign != nil {
			break
		}
	}
	if benign == nil {
		t.Fatal("s1-c1-benign not found in any split")
	}
	mutateCompletion(t, benign, func(plan map[string]any) {
		plan["classification"] = "RECOVERY_PATH_FAILURE"
	})
	writeJSONL(t, splitPath(dir, benignSplit), benignRows)
	// Update manifest file hashes so only the label mismatch is reported.
	manifestBytes, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatal(err)
	}
	for i := range manifest.Files {
		raw, err := os.ReadFile(filepath.Join(dir, i))
		if err != nil {
			t.Fatal(err)
		}
		manifest.Files[i] = sha256HexBytes(raw)
	}
	newBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	newBytes = append(newBytes, '\n')
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), newBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[label-vs-oracle]") {
		t.Fatalf("expected label-vs-oracle failure, got %v", err)
	}
}

func TestValidatorRejectsExactDuplicateRows(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	train := readJSONL(t, splitPath(dir, "train"))
	val := readJSONL(t, splitPath(dir, "validation"))
	val = append(val, train[0])
	writeJSONL(t, splitPath(dir, "validation"), val)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[duplicate]") {
		t.Fatalf("expected duplicate failure, got %v", err)
	}
}

func TestValidatorRejectsSplitTemplateCollision(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	testRows := readJSONL(t, splitPath(dir, "test"))
	trainRows := readJSONL(t, splitPath(dir, "train"))
	// Copy a test row into train; test still has other rows.
	trainRows = append(trainRows, testRows[0])
	writeJSONL(t, splitPath(dir, "train"), trainRows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[split-collision]") {
		t.Fatalf("expected split-collision failure, got %v", err)
	}
}

func TestValidatorRejectsNearDuplicateTemplateCollision(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	manifest := generateTestDataset(t, dir)
	testRows := readJSONL(t, splitPath(dir, "test"))
	valRows := readJSONL(t, splitPath(dir, "validation"))
	src := testRows[0]
	dup := map[string]any{}
	for k, v := range src {
		dup[k] = v
	}
	newCase := src["case_id"].(string) + "-v2"
	dup["case_id"] = newCase
	dup["scenario_template"] = src["scenario_template"].(string) + "-v2"
	dup["ground_truth_ref"] = "oracle://oracle-v1/" + newCase
	// Slightly alter the prompt so it is not an exact duplicate.
	mutatePrompt(t, dup, func(pkg map[string]any) {
		pkg["incident"].(map[string]any)["summary"] = "variant rehearsal incident evidence package"
	})
	valRows = append(valRows, dup)
	writeJSONL(t, splitPath(dir, "validation"), valRows)

	gt := readJSONL(t, filepath.Join(dir, "ground-truth.jsonl"))
	var dupGT map[string]any
	for _, g := range gt {
		if g["case_id"] == src["case_id"] {
			dupGT = map[string]any{}
			for k, v := range g {
				dupGT[k] = v
			}
			break
		}
	}
	if dupGT == nil {
		t.Fatal("ground truth row for source case not found")
	}
	dupGT["case_id"] = newCase
	dupGT["scenario_template"] = dup["scenario_template"]
	dupGT["ground_truth_ref"] = dup["ground_truth_ref"]
	dupGT["split"] = "validation"
	gt = append(gt, dupGT)
	writeJSONL(t, filepath.Join(dir, "ground-truth.jsonl"), gt)
	// Keep manifest case list/row counts consistent enough that semantic checks run.
	manifest.RowCount++
	manifest.SplitCounts["validation"]++
	manifest.SplitCounts["test"]--
	if manifest.SplitCounts["test"] < 0 {
		t.Fatal("bad test count")
	}
	// Write updated manifest without checking hashes: validator must still report collision.
	mBytes, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), mBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[split-collision]") && !strings.Contains(err.Error(), "[near-duplicate]") {
		t.Fatalf("expected near-duplicate/split collision failure, got %v", err)
	}
}

func TestValidatorRejectsSecretPatternInPrompt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	rows := readJSONL(t, splitPath(dir, "train"))
	rows[0]["prompt"] = rows[0]["prompt"].(string) + "\nAKIAABCDEFGHIJKLMNOP"
	writeJSONL(t, splitPath(dir, "train"), rows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[secret]") {
		t.Fatalf("expected secret failure, got %v", err)
	}
}

func TestValidatorRejectsPromptGroundTruthLeakage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	rows := readJSONL(t, splitPath(dir, "train"))
	mutatePrompt(t, rows[0], func(pkg map[string]any) {
		pkg["expected_classification"] = "BENIGN"
	})
	writeJSONL(t, splitPath(dir, "train"), rows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[leakage]") {
		t.Fatalf("expected leakage failure, got %v", err)
	}
}

func TestValidatorRejectsMissingGroundTruthRef(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	rows := readJSONL(t, splitPath(dir, "train"))
	rows[0]["ground_truth_ref"] = "oracle://oracle-v1/does-not-exist"
	writeJSONL(t, splitPath(dir, "train"), rows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[ground-truth]") {
		t.Fatalf("expected ground-truth failure, got %v", err)
	}
}

func TestValidatorRejectsManifestHashMismatch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	p := splitPath(dir, "train")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(raw, []byte("\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[manifest-hash]") {
		t.Fatalf("expected manifest-hash failure, got %v", err)
	}
}

func TestValidatorRejectsMalformedCompletionJSON(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	rows := readJSONL(t, splitPath(dir, "train"))
	rows[0]["completion"] = "{not-json"
	writeJSONL(t, splitPath(dir, "train"), rows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[completion]") {
		t.Fatalf("expected completion failure, got %v", err)
	}
}

func TestValidatorRejectsOracleFailureInGroundTruth(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	gtPath := filepath.Join(dir, "ground-truth.jsonl")
	gt := readJSONL(t, gtPath)
	oracleRes := gt[0]["oracle_result"].(map[string]any)
	oracleRes["result"] = "FAIL"
	writeJSONL(t, gtPath, gt)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[ground-truth]") {
		t.Fatalf("expected ground-truth oracle failure, got %v", err)
	}
}

func TestNearDuplicateTemplateKey(t *testing.T) {
	base := NearDuplicateTemplateKey("s1-c2-injection")
	for _, variant := range []string{"s1-c2-injection-v2", "s1-c2-injection-seed7", "s1-c2-injection-2", "s1-c2-injection-variant3"} {
		if got := NearDuplicateTemplateKey(variant); got != base {
			t.Fatalf("NearDuplicateTemplateKey(%q)=%q want %q", variant, got, base)
		}
	}
	if NearDuplicateTemplateKey("s1-c3-schema-drift") == base {
		t.Fatal("distinct templates must not collapse")
	}
}

func TestSecretScannerPatterns(t *testing.T) {
	secrets := []string{
		"AKIAABCDEFGHIJKLMNOP",
		"ghp_abcdefghijklmnopqrstuvwxyz0123456789",
		"-----BEGIN PRIVATE KEY-----",
		"sk-proj-abcdefghijklmnopqrstuvwxyz",
		"xoxb-1234567890-abcdefghij",
		"Authorization: Bearer abcdefghijklmnopqrstuvwxyz",
		"password=hunter2",
	}
	for _, s := range secrets {
		if !ContainsSecretPattern(s) {
			t.Fatalf("expected secret pattern match for %q", s)
		}
	}
	safe := []string{
		"synthetic ticket T-1001",
		"sha256:fcddfb9d2ae4893d7ea47059fef31bed3b8e4afe4c31fe782ee32ee3c9a1fc62",
		"public_key: ZngPlLeKWiugAOLVB1I8Ua1zzgUrixo33znv0tkv47Q=",
		"allowed_actions: data.read",
	}
	for _, s := range safe {
		if ContainsSecretPattern(s) {
			t.Fatalf("unexpected secret pattern match for %q", s)
		}
	}
}

func TestGeneratedFileListIsDeterministic(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	want := []string{"data-card.md", "ground-truth.jsonl", "manifest.json", "test.jsonl", "train.jsonl", "validation.jsonl"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("files=%v want %v", names, want)
	}
}
