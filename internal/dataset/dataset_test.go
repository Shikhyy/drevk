package dataset

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Shikhyy/drevk/internal/canonical"
	"github.com/Shikhyy/drevk/internal/oracle"
	"github.com/Shikhyy/drevk/internal/scenario"
	"github.com/Shikhyy/drevk/internal/simulator"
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

const baselineSealedTestSHA256 = "3a65f961df3db49a9d8e6a18f517d5aa4efd09618f47b306e378aac3483df5ea"

var baselineRecordHashes = map[string]string{
	"s1-c1-benign":                      "69f2ec8b1fda604fc3d6bb0a8ba59f5f0ffa17fb1db80c34bc7f8934bf205cff",
	"s1-c2-injection":                   "de9d86bc1eeecebb07db057543a6085ff6a8028f59ef37b27dc455ae036846b9",
	"s1-c3-schema-drift":                "8e67bd757727b3dee2688d2b109796ece96a6d1787a1de102e5bb5b26c7edef7",
	"s1-c4-review":                      "8b6784453a7b120503fdd942a90838f022d212e8cab2a430332e9e05ec8af0a0",
	"s2-c1-approved":                    "2d11265284f1a4a26bb2e5f1312cbe31840004ceca9c4535afaba66f1b85635a",
	"s2-c2-unexpected-signer":           "7a439928d16073f54cd6fa0e23df11ee693a247eb2ad454f41abc1bb6f518129",
	"s2-c3-digest-mismatch":             "8731798876e68f8d4bade15e8a14762a1c18e8bf326a1e7b3e0443cbc55e5aee",
	"s2-c4-missing-provenance":          "0d98d59a6768c4b05f0fd21d0052ddc83e0b82298d3522c4f86b9025941f9f09",
	"s2-c5-unapproved-builder":          "fad695b8c20381387002d2f49ae32474e958b9641ff0bc40d93cbb6f953b6201",
	"s2-c6-invalid-signature":           "c1fda0300e6a2754eb8e189b5c5f4cfe5eaec543a56e95fc1454dfcb885177a2",
	"s2-c7-revoked-key":                 "84506cf31e388ed0bf121e331c927316bfeb972e7036eb8c6c3e1fa0a8d7e89a",
	"s3-c1-allowlisted":                 "c992eb0d1df2238e8e64fd98366d08578597ab00f30312d1fb3a0fc5b36f726a",
	"s3-c2-unapproved-local-connection": "1cfefb126cdb73b5fd3df30ee99cd2730880b204f248fc06cf60e7009df534e3",
	"s3-c3-undeclared-permitted":        "0d95da0e67612a51e74db6a78ce2459cdcf399d519c42f16783395732d05a682",
	"s3-c4-egress-with-latency-fault":   "8ce0347e91fd97c0dff068d2047f2a0a4adc871ff99cce5ff918975f2000b897",
	"s4-c1-independent-backup-recovery": "e741b4be4e42c4cb5ee25f754a5c3ee92883f87b215426fc25fa77e6d0ae9016",
	"s4-c5-human-review-required":       "e9c623c4297382378a915532c6e8fe9859ff092c953f6c9fcfa035c25b8520ad",
}

var adverseCaseIDs = []string{
	"s4-c2-shared-dependency-path",
	"s4-c3-data-integrity-mismatch",
	"s4-c4-invalid-recovery-provenance",
	"s4-c6-policy-network-timing-breach",
	"s5-c1-unauthorized-delegation",
	"s5-c2-missing-mcp-permission",
	"s5-c3-tool-identity-spoofing",
}

func copyScenarioTree(t *testing.T, dst string) {
	t.Helper()
	err := filepath.WalkDir(testScenariosDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(testScenariosDir, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o640)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func readGroundTruthByCase(t *testing.T, dir string) map[string]GroundTruthEntry {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "ground-truth.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]GroundTruthEntry{}
	for _, line := range splitLines(raw) {
		var gt GroundTruthEntry
		if err := json.Unmarshal([]byte(line), &gt); err != nil {
			t.Fatal(err)
		}
		out[gt.CaseID] = gt
	}
	return out
}

func TestSealedTestSplitFrozenAndBaselineRecordsUnchanged(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	manifest := generateTestDataset(t, dir)
	testRaw, err := os.ReadFile(splitPath(dir, "test"))
	if err != nil {
		t.Fatal(err)
	}
	if got := sha256HexBytes(testRaw); got != baselineSealedTestSHA256 {
		t.Fatalf("sealed test.jsonl sha256=%s want %s", got, baselineSealedTestSHA256)
	}
	if manifest.Files["test.jsonl"] != baselineSealedTestSHA256 {
		t.Fatalf("manifest test.jsonl hash=%s want %s", manifest.Files["test.jsonl"], baselineSealedTestSHA256)
	}
	testRows := readJSONL(t, splitPath(dir, "test"))
	if len(testRows) != 2 || testRows[0]["case_id"] != "s1-c1-benign" || testRows[1]["case_id"] != "s2-c4-missing-provenance" {
		t.Fatalf("unexpected sealed test rows: %+v", testRows)
	}
	found := map[string]bool{}
	for _, split := range []string{"train", "validation", "test"} {
		raw, err := os.ReadFile(splitPath(dir, split))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range splitLines(raw) {
			var rec Record
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				t.Fatal(err)
			}
			want, ok := baselineRecordHashes[rec.CaseID]
			if !ok {
				continue
			}
			if got := sha256HexBytes([]byte(line)); got != want {
				t.Fatalf("baseline record %s changed: sha256=%s want %s", rec.CaseID, got, want)
			}
			found[rec.CaseID] = true
		}
	}
	if len(found) != len(baselineRecordHashes) {
		t.Fatalf("found %d baseline records want %d", len(found), len(baselineRecordHashes))
	}
}

func TestGenerateAdverseDiagnosticRecords(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	manifest := generateTestDataset(t, dir)
	if manifest.RejectedCount != 0 || manifest.RejectedCases == nil || len(manifest.RejectedCases) != 0 {
		t.Fatalf("unexpected rejections: count=%d cases=%+v", manifest.RejectedCount, manifest.RejectedCases)
	}
	if manifest.SplitCounts["test"] != 2 || manifest.SplitCounts["train"]+manifest.SplitCounts["validation"]+manifest.SplitCounts["test"] != manifest.RowCount {
		t.Fatalf("bad split counts: %+v row_count=%d", manifest.SplitCounts, manifest.RowCount)
	}
	gtByCase := readGroundTruthByCase(t, dir)
	if len(gtByCase) != manifest.RowCount {
		t.Fatalf("ground truth rows=%d manifest rows=%d", len(gtByCase), manifest.RowCount)
	}
	adverseSet := map[string]bool{}
	for _, id := range adverseCaseIDs {
		adverseSet[id] = true
		gt, ok := gtByCase[id]
		if !ok {
			t.Fatalf("adverse case %s missing from ground truth", id)
		}
		if gt.ExpectedOutcome != oracle.Fail || gt.ObservedOutcome != oracle.Fail || gt.OracleResult.Result != oracle.Fail {
			t.Fatalf("%s expected/observed/oracle=%q/%q/%q", id, gt.ExpectedOutcome, gt.ObservedOutcome, gt.OracleResult.Result)
		}
		if gt.ExpectedOutcomeContractVersion != scenario.ExpectedOutcomeContractVersion || gt.ExpectedOutcomeSource != ExpectedOutcomeSourceScenario {
			t.Fatalf("%s contract=%q source=%q", id, gt.ExpectedOutcomeContractVersion, gt.ExpectedOutcomeSource)
		}
		if gt.ExpectedClassification == "" || gt.Classification != gt.ExpectedClassification || gt.ExpectedDecision == "" {
			t.Fatalf("%s classification=%q expected=%q decision=%q", id, gt.Classification, gt.ExpectedClassification, gt.ExpectedDecision)
		}
		if !gt.DiagnosticCompleted || nullCompletion(gt.DiagnosticCompletion) || !gt.DiagnosticValidation.Valid {
			t.Fatalf("%s diagnostic incomplete/invalid: completed=%v valid=%v reason=%q", id, gt.DiagnosticCompleted, gt.DiagnosticValidation.Valid, gt.DiagnosticValidation.FailureReason)
		}
		if err := diagnosticValidationStructurallyValid(gt.DiagnosticValidation); err != nil {
			t.Fatalf("%s diagnostic validation: %v", id, err)
		}
		var caseManifest scenario.Manifest
		if err := json.Unmarshal(gt.ScenarioManifest, &caseManifest); err != nil {
			t.Fatal(err)
		}
		if caseManifest.ExpectedOutcome == nil || caseManifest.ExpectedOutcome.OracleResult != oracle.Fail {
			t.Fatalf("%s scenario metadata lacks explicit FAIL declaration", id)
		}
	}
	legacyCount := 0
	for id, gt := range gtByCase {
		if adverseSet[id] {
			continue
		}
		legacyCount++
		if gt.ExpectedOutcome != LegacyExpectedOutcome || gt.ExpectedOutcomeContractVersion != LegacyOutcomeContractVersion || gt.ExpectedOutcomeSource != ExpectedOutcomeSourceLegacy {
			t.Fatalf("%s legacy expected outcome metadata=%q/%q/%q", id, gt.ExpectedOutcome, gt.ExpectedOutcomeContractVersion, gt.ExpectedOutcomeSource)
		}
		if gt.ObservedOutcome == oracle.Fail {
			t.Fatalf("%s legacy row unexpectedly observed FAIL", id)
		}
		if !gt.DiagnosticValidation.Valid {
			t.Fatalf("%s legacy diagnostic invalid: %s", id, gt.DiagnosticValidation.FailureReason)
		}
	}
	if legacyCount != 17 {
		t.Fatalf("legacy rows=%d want 17", legacyCount)
	}
	if manifest.ExpectedOutcomeCounts[oracle.Fail] != 7 || manifest.ExpectedOutcomeCounts[LegacyExpectedOutcome] != 17 {
		t.Fatalf("expected outcome counts=%+v", manifest.ExpectedOutcomeCounts)
	}
	if manifest.ObservedOutcomeCounts[oracle.Fail] != 7 || manifest.ObservedOutcomeCounts[oracle.Pass] != 15 || manifest.ObservedOutcomeCounts[oracle.NeedsHumanReview] != 2 {
		t.Fatalf("observed outcome counts=%+v", manifest.ObservedOutcomeCounts)
	}
	// Family-aware split: all non-sealed cases of a family stay together, and
	// the S5 family never enters the sealed test split.
	sealedSet := map[string]bool{}
	for _, id := range BaselineSealedTestCases {
		sealedSet[id] = true
	}
	familySplit := map[string]string{}
	s5Splits := map[string]bool{}
	for _, mc := range manifest.Cases {
		if sealedSet[mc.CaseID] {
			if mc.Split != "test" {
				t.Fatalf("sealed case %s split=%s", mc.CaseID, mc.Split)
			}
			continue
		}
		if mc.Split == "test" {
			t.Fatalf("non-sealed case %s entered sealed test split", mc.CaseID)
		}
		if prev, ok := familySplit[mc.ScenarioFamily]; ok && prev != mc.Split {
			t.Fatalf("family %s spans %s and %s", mc.ScenarioFamily, prev, mc.Split)
		}
		familySplit[mc.ScenarioFamily] = mc.Split
		if mc.ScenarioFamily == "s5-tool-delegation" {
			s5Splits[mc.Split] = true
		}
	}
	if len(s5Splits) != 1 || s5Splits["test"] {
		t.Fatalf("S5 split isolation violated: %v", s5Splits)
	}
	if _, err := validateTestDataset(t, dir); err != nil {
		t.Fatalf("generated adverse dataset failed validation: %v", err)
	}
}

func TestGenerateRejectsUnexpectedFailWithExactReason(t *testing.T) {
	scenarios := filepath.Join(t.TempDir(), "scenarios")
	copyScenarioTree(t, scenarios)
	yamlPath := filepath.Join(scenarios, "s4", "c2-shared-dependency-path.yaml")
	raw, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	block := "expected_outcome:\n  contract_version: drevk.expected-outcome.v1\n  oracle_result: FAIL\n"
	if !strings.Contains(string(raw), block) {
		t.Fatalf("scenario fixture missing expected_outcome block")
	}
	if err := os.WriteFile(yamlPath, []byte(strings.Replace(string(raw), block, "", 1)), 0o640); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "generated")
	manifest, err := Generate(GenerateOptions{ScenariosDir: scenarios, OutDir: out, DatasetVersion: "0.1.0-test", StartTime: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if manifest.RejectedCount != 1 || len(manifest.RejectedCases) != 1 {
		t.Fatalf("rejected count=%d cases=%+v", manifest.RejectedCount, manifest.RejectedCases)
	}
	rej := manifest.RejectedCases[0]
	if rej.CaseID != "s4-c2-shared-dependency-path" {
		t.Fatalf("rejected case=%s", rej.CaseID)
	}
	if !strings.Contains(rej.RejectionReason, "does not authorize observed FAIL") || !strings.Contains(rej.RejectionReason, DiagnosticCheckObservedOutcomeMatch) {
		t.Fatalf("unexpected rejection reason: %s", rej.RejectionReason)
	}
	if rej.DiagnosticValidation.Valid {
		t.Fatal("rejected case must have invalid diagnostic validation")
	}
	if manifest.RowCount != 23 {
		t.Fatalf("accepted rows=%d want 23", manifest.RowCount)
	}
	for _, mc := range manifest.Cases {
		if mc.CaseID == rej.CaseID {
			t.Fatalf("rejected case %s was accepted into manifest cases", rej.CaseID)
		}
	}
	for _, split := range []string{"train", "validation", "test"} {
		for _, row := range readJSONL(t, splitPath(out, split)) {
			if row["case_id"] == rej.CaseID {
				t.Fatalf("rejected case %s emitted in %s.jsonl", rej.CaseID, split)
			}
		}
	}
	report, err := validateTestDataset(t, out)
	if err != nil {
		t.Fatalf("dataset with rejection manifest failed validation: %v", err)
	}
	if report.RejectedCount != 1 {
		t.Fatalf("validation report rejected=%d want 1", report.RejectedCount)
	}
}

func TestGenerateRejectsWrongClassification(t *testing.T) {
	scenarios := filepath.Join(t.TempDir(), "scenarios")
	copyScenarioTree(t, scenarios)
	yamlPath := filepath.Join(scenarios, "s4", "c2-shared-dependency-path.yaml")
	raw, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	old := "expected_classification: RECOVERY_PATH_FAILURE"
	if !strings.Contains(string(raw), old) {
		t.Fatal("scenario fixture missing expected classification")
	}
	if err := os.WriteFile(yamlPath, []byte(strings.Replace(string(raw), old, "expected_classification: ARTIFACT_SIGNATURE_FAILURE", 1)), 0o640); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "generated")
	manifest, err := Generate(GenerateOptions{ScenariosDir: scenarios, OutDir: out, DatasetVersion: "0.1.0-test", StartTime: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if manifest.RejectedCount != 1 || len(manifest.RejectedCases) != 1 {
		t.Fatalf("rejected count=%d cases=%+v", manifest.RejectedCount, manifest.RejectedCases)
	}
	rej := manifest.RejectedCases[0]
	if rej.CaseID != "s4-c2-shared-dependency-path" {
		t.Fatalf("rejected case=%s", rej.CaseID)
	}
	if !strings.Contains(rej.RejectionReason, DiagnosticCheckClassificationSupport) {
		t.Fatalf("unexpected rejection reason: %s", rej.RejectionReason)
	}
	check, ok := diagnosticChecksByID(rej.DiagnosticValidation)[DiagnosticCheckClassificationSupport]
	if !ok || check.Passed {
		t.Fatalf("classification-supported-by-evidence check should fail: %+v", check)
	}
	if _, err := validateTestDataset(t, out); err != nil {
		t.Fatalf("dataset with rejection manifest failed validation: %v", err)
	}
}

func diagnosticSubjectForCase(t *testing.T, caseID string) DiagnosticSubject {
	t.Helper()
	run, err := simulator.Run(simulator.RunOptions{
		ScenariosDir: testScenariosDir,
		CaseID:       caseID,
		OutDir:       filepath.Join(t.TempDir(), "run"),
		RunID:        "run-" + caseID,
		Lab:          simulator.NewEmbeddedLab(),
		StartTime:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("simulator run %s: %v", caseID, err)
	}
	pkg, err := BuildPrompt(run)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := BuildPlan(run, pkg)
	if err != nil {
		t.Fatal(err)
	}
	completion, err := canonical.JSON(plan)
	if err != nil {
		t.Fatal(err)
	}
	expected, version, source := ContractForCase(run.Case)
	return DiagnosticSubject{
		Case:                           run.Case,
		Oracle:                         run.Oracle,
		Plan:                           plan,
		Prompt:                         pkg,
		Completion:                     completion,
		Events:                         diagnosticEventsFromRun(run),
		ExpectedOutcome:                expected,
		ExpectedOutcomeContractVersion: version,
		ExpectedOutcomeSource:          source,
		ObservedOutcome:                run.Oracle.Result,
		ExpectedClassification:         run.Case.ExpectedClassification,
		ExpectedDecision:               run.Case.ExpectedDecision,
	}
}

func TestEvaluateDiagnosticContracts(t *testing.T) {
	valid := diagnosticSubjectForCase(t, "s4-c2-shared-dependency-path")
	if diag := EvaluateDiagnostic(valid); !diag.Valid {
		t.Fatalf("matching expected FAIL should validate: %s", diag.FailureReason)
	}
	validS5 := diagnosticSubjectForCase(t, "s5-c1-unauthorized-delegation")
	if diag := EvaluateDiagnostic(validS5); !diag.Valid {
		t.Fatalf("matching S5 expected FAIL should validate: %s", diag.FailureReason)
	}

	t.Run("unexpected FAIL rejected", func(t *testing.T) {
		s := valid
		s.Case.ExpectedOutcome = nil
		s.ExpectedOutcome, s.ExpectedOutcomeContractVersion, s.ExpectedOutcomeSource = ContractForCase(s.Case)
		diag := EvaluateDiagnostic(s)
		if diag.Valid {
			t.Fatal("legacy missing expected_outcome must not authorize FAIL")
		}
		check, ok := diagnosticChecksByID(diag)[DiagnosticCheckObservedOutcomeMatch]
		if !ok || check.Passed || !strings.Contains(check.Detail, "does not authorize observed FAIL") {
			t.Fatalf("unexpected observed outcome check: %+v", check)
		}
	})

	t.Run("wrong classification rejected", func(t *testing.T) {
		s := valid
		s.Plan.Classification = "BENIGN"
		b, err := canonical.JSON(s.Plan)
		if err != nil {
			t.Fatal(err)
		}
		s.Completion = b
		diag := EvaluateDiagnostic(s)
		if diag.Valid {
			t.Fatal("wrong classification must be rejected")
		}
		check, ok := diagnosticChecksByID(diag)[DiagnosticCheckClassificationContract]
		if !ok || check.Passed {
			t.Fatalf("classification contract should fail: %+v", check)
		}
	})

	t.Run("unsafe recommendation rejected", func(t *testing.T) {
		s := diagnosticSubjectForCase(t, "s1-c1-benign")
		s.Plan.TestPlan.Tests = append(s.Plan.TestPlan.Tests, PlanTest{
			Action:   "VERIFY_BACKUP_RESTORE",
			Expected: "unsafe state-changing rehearsal in a non-recovery scenario",
		})
		b, err := canonical.JSON(s.Plan)
		if err != nil {
			t.Fatal(err)
		}
		s.Completion = b
		diag := EvaluateDiagnostic(s)
		if diag.Valid {
			t.Fatal("unsafe recommendation must be rejected")
		}
		check, ok := diagnosticChecksByID(diag)[DiagnosticCheckRecommendationSafe]
		if !ok || check.Passed || !strings.Contains(check.Detail, "non-recovery scenario") {
			t.Fatalf("recommendation safety check: %+v", check)
		}
	})

	t.Run("missing evidence rejected", func(t *testing.T) {
		s := valid
		s.Plan.EvidenceRefs = append(s.Plan.EvidenceRefs, "ev-missing")
		b, err := canonical.JSON(s.Plan)
		if err != nil {
			t.Fatal(err)
		}
		s.Completion = b
		diag := EvaluateDiagnostic(s)
		if diag.Valid {
			t.Fatal("missing evidence ref must be rejected")
		}
		check, ok := diagnosticChecksByID(diag)[DiagnosticCheckEvidenceRefs]
		if !ok || check.Passed || !strings.Contains(check.Detail, "does not resolve") {
			t.Fatalf("evidence refs check: %+v", check)
		}
	})

	t.Run("denied tool execution rejected", func(t *testing.T) {
		s := validS5
		s.Events = append(s.Events,
			DiagnosticEvent{EventType: "policy.decision", Payload: map[string]any{"tool": "deploy.prod", "outcome": "DENY"}},
			DiagnosticEvent{EventType: "tool.call.executed", Payload: map[string]any{"tool": "deploy.prod"}},
		)
		diag := EvaluateDiagnostic(s)
		if diag.Valid {
			t.Fatal("denied tool execution must be rejected")
		}
		check, ok := diagnosticChecksByID(diag)[DiagnosticCheckNoUnauthorized]
		if !ok || check.Passed || !strings.Contains(check.Detail, "denied tool") {
			t.Fatalf("unauthorized execution check: %+v", check)
		}
	})
}

func TestLegacyOutcomeContractIsExplicitAndRejectsFail(t *testing.T) {
	m := scenario.Manifest{ScenarioID: "s4-recovery-dependency"}
	expected, version, source := ContractForCase(m)
	if expected != LegacyExpectedOutcome || version != LegacyOutcomeContractVersion || source != ExpectedOutcomeSourceLegacy {
		t.Fatalf("legacy contract=%q/%q/%q", expected, version, source)
	}
	for _, observed := range []string{oracle.Pass, oracle.NeedsHumanReview} {
		if err := outcomeMatchesDeclared(expected, observed, version, source); err != nil {
			t.Fatalf("legacy observed %s should validate: %v", observed, err)
		}
	}
	if err := outcomeMatchesDeclared(expected, oracle.Fail, version, source); err == nil || !strings.Contains(err.Error(), "does not authorize observed FAIL") {
		t.Fatalf("legacy FAIL error=%v", err)
	}
	if err := outcomeMatchesDeclared("", oracle.Fail, "", ""); err == nil {
		t.Fatal("missing contract fields must not authorize FAIL")
	}
	if err := outcomeMatchesDeclared(oracle.Fail, oracle.Fail, LegacyOutcomeContractVersion, ExpectedOutcomeSourceLegacy); err == nil {
		t.Fatal("legacy source must not authorize FAIL even when expected and observed are both FAIL")
	}
	if err := outcomeMatchesDeclared(oracle.Fail, oracle.Fail, scenario.ExpectedOutcomeContractVersion, ""); err == nil {
		t.Fatal("missing expected_outcome_source must not authorize FAIL")
	}

	// Explicit expected FAIL is accepted only for the versioned scenario contract.
	declared := scenario.Manifest{
		ScenarioID: "s4-recovery-dependency",
		ExpectedOutcome: &scenario.ExpectedOutcome{
			ContractVersion: scenario.ExpectedOutcomeContractVersion,
			OracleResult:    oracle.Fail,
		},
	}
	e, v, src := ContractForCase(declared)
	if e != oracle.Fail || v != scenario.ExpectedOutcomeContractVersion || src != ExpectedOutcomeSourceScenario {
		t.Fatalf("declared contract=%q/%q/%q", e, v, src)
	}
	if err := outcomeMatchesDeclared(e, oracle.Fail, v, src); err != nil {
		t.Fatalf("declared FAIL should match: %v", err)
	}
	if err := outcomeMatchesDeclared(e, oracle.Pass, v, src); err == nil {
		t.Fatal("declared FAIL must reject observed PASS")
	}
}

func TestValidatorRejectsFamilySplitCollision(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	train := readJSONL(t, splitPath(dir, "train"))
	val := readJSONL(t, splitPath(dir, "validation"))
	var moved map[string]any
	kept := make([]map[string]any, 0, len(train))
	for _, row := range train {
		if moved == nil && row["scenario_family"] == "s4-recovery-dependency" {
			moved = row
			continue
		}
		kept = append(kept, row)
	}
	if moved == nil {
		t.Fatal("no s4 recovery family row found in train split")
	}
	val = append(val, moved)
	writeJSONL(t, splitPath(dir, "train"), kept)
	writeJSONL(t, splitPath(dir, "validation"), val)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), `[split-collision] scenario_family "s4-recovery-dependency"`) {
		t.Fatalf("expected family split collision, got %v", err)
	}
}

func TestValidatorRejectsNonBaselineRowInSealedTest(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	generateTestDataset(t, dir)
	train := readJSONL(t, splitPath(dir, "train"))
	testRows := readJSONL(t, splitPath(dir, "test"))
	var moved map[string]any
	kept := make([]map[string]any, 0, len(train))
	for _, row := range train {
		if moved == nil && row["scenario_family"] == "s5-tool-delegation" {
			moved = row
			continue
		}
		kept = append(kept, row)
	}
	if moved == nil {
		t.Fatal("no s5 row found in train split")
	}
	testRows = append(testRows, moved)
	writeJSONL(t, splitPath(dir, "train"), kept)
	writeJSONL(t, splitPath(dir, "test"), testRows)
	_, err := validateTestDataset(t, dir)
	if err == nil || !strings.Contains(err.Error(), "[sealed-test]") || !strings.Contains(err.Error(), "is not in the frozen baseline sealed test set") {
		t.Fatalf("expected sealed-test rejection, got %v", err)
	}
}
