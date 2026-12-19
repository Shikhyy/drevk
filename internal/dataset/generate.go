package dataset

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Shikhyy/drevk/internal/canonical"
	"github.com/Shikhyy/drevk/internal/scenario"
	"github.com/Shikhyy/drevk/internal/simulator"
)

var variantSuffixPattern = regexp.MustCompile(`(?i)([-_](?:v|variant|seed|run|sample|case)?[0-9]+)+$`)
var separatorPattern = regexp.MustCompile(`[-_]+`)

// NearDuplicateTemplateKey normalizes template variants (for example -v2,
// -seed7 or -2) to the same leakage-control group.
func NearDuplicateTemplateKey(template string) string {
	s := strings.ToLower(strings.TrimSpace(template))
	s = variantSuffixPattern.ReplaceAllString(s, "")
	s = separatorPattern.ReplaceAllString(s, "-")
	return strings.Trim(s, "-_")
}

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type pendingRow struct {
	record          Record
	groundTruth     GroundTruthEntry
	groupKey        string
	promptBytes     []byte
	completionBytes []byte
}

func datasetLimitations(m *Manifest) []string {
	totalCases := m.RowCount + m.RejectedCount
	return []string{
		fmt.Sprintf("Dataset currently contains only the deterministic simulator scenario cases implemented in this repository; the illustrative 2,400-row target in docs/08-dataset-specification.md is not met. Current row count is %d (%d train, %d validation, %d test) from %d scenario cases; %d rejected.", m.RowCount, m.SplitCounts["train"], m.SplitCounts["validation"], m.SplitCounts["test"], totalCases, m.RejectedCount),
		"Adverse-outcome scenarios (S4 c2/c3/c4/c6 and S5 c1/c2/c3) are emitted as valid diagnostic records only when scenario metadata declares expected_outcome.oracle_result: FAIL under drevk.expected-outcome.v1, the observed oracle result is FAIL, and every independent diagnostic check passes. Cases failing validation stay in manifest.rejected_cases with their exact reason.",
		"The S5 tool-delegation family uses the shared local recovery rehearsal plus a synthetic MCP delegation observation; it is not a production MCP gateway deployment. Its adverse cases derive IDENTITY_OR_DELEGATION_VIOLATION from failed tool-delegation-authorized evidence, not from recovery/artifact labels.",
		"S4 classification reconciliation against scenario YAML, oracle events and evidence found no taxonomy mismatch requiring migration: s4-c2/c3/c6 derive RECOVERY_PATH_FAILURE, and s4-c4 derives ARTIFACT_SIGNATURE_FAILURE paired with the recovery-context decision reject-recovery-path. All 17 pre-M4 record payloads remain byte-identical; non-sealed S3/S4 cases were reassigned to family-pure splits, while the two sealed test rows remain byte-identical.",
		"All events, artifacts, keys, network observations and recovery measurements are synthetic fixtures; no production infrastructure, customer data or external targets were used.",
		"Runs used the in-process embedded deterministic lab; Docker Compose runtime isolation, the Cosign CLI and OPA were not exercised.",
		"This dataset is not a substitute for independent human review of ambiguous or compound incidents.",
		"The final test split is sealed and frozen to the baseline two cases (s1-c1-benign, s2-c4-missing-provenance): do not upload it to Adaption or use it for training, prompt tuning or model selection.",
		"A final dataset licence has not been selected; see LICENSE-NOTE.md and datasets/SOURCES.md before redistribution.",
	}
}

func manifestHashOf(c scenario.Manifest) (json.RawMessage, string, error) {
	b, err := canonical.JSON(c)
	if err != nil {
		return nil, "", err
	}
	hash, err := canonical.SHA256JSON(c)
	if err != nil {
		return nil, "", err
	}
	return json.RawMessage(b), hash, nil
}

func diagnosticEventsFromRun(run *simulator.RunResult) []DiagnosticEvent {
	out := make([]DiagnosticEvent, 0, len(run.Events))
	for _, ev := range run.Events {
		out = append(out, DiagnosticEvent{EventType: ev.EventType, Payload: ev.Payload})
	}
	return out
}

func buildGroundTruth(run *simulator.RunResult, pkg PromptPackage, split, groupKey, template, envID, gtRef string, plan Plan, manifestRaw json.RawMessage, manifestHash string, expectedOutcome, expectedVersion, expectedSource string, completionRaw []byte, diag DiagnosticValidation) GroundTruthEntry {
	var sourceIDs, evidenceIDs []string
	var rawOutcomes = []RawVerifierOutcome{}
	for _, ev := range run.Events {
		if ev.EventType != "evidence.registered" {
			continue
		}
		sourceRef := asString(ev.Payload["source_ref"])
		sourceIDs = appendUniqueStrings(sourceIDs, sourceRef)
		evID := asString(ev.Payload["evidence_id"])
		evidenceIDs = appendUniqueStrings(evidenceIDs, evID)
		kind := asString(ev.Payload["kind"])
		if kind == "artifact_verifier_output" || kind == "recovery_artifact_verifier_output" {
			rawOutcomes = append(rawOutcomes, RawVerifierOutcome{
				EvidenceID:    evID,
				Kind:          kind,
				SourceRef:     sourceRef,
				ContentSHA256: asString(ev.Payload["content_sha256"]),
				Raw:           asString(ev.Payload["content"]),
			})
		}
	}
	nodeIDs := []string{}
	var edgeIDs []string
	if run.Graph != nil {
		for _, n := range run.Graph.Nodes {
			nodeIDs = append(nodeIDs, n.ID)
		}
		for _, e := range run.Graph.Edges {
			edgeIDs = append(edgeIDs, e.EdgeID)
		}
	}
	eventSequence := make([]EventRecord, 0, len(run.Events))
	for _, ev := range run.Events {
		eventSequence = append(eventSequence, EventRecord{
			SequenceNumber:  ev.SequenceNumber,
			EventID:         ev.EventID,
			EventType:       ev.EventType,
			SourceComponent: ev.SourceComponent,
			ObservedAt:      ev.ObservedAt,
		})
	}
	head := ""
	if len(run.Events) > 0 {
		head = run.Events[len(run.Events)-1].Integrity.Hash
	}
	gtVersion := run.Case.GroundTruthVersion
	if gtVersion == "" {
		gtVersion = GroundTruthVersion
	}
	return GroundTruthEntry{
		GroundTruthRef:                 gtRef,
		Split:                          split,
		CaseID:                         run.Case.CaseID,
		ScenarioID:                     run.Case.ScenarioID,
		ScenarioFamily:                 run.Case.ScenarioID,
		ScenarioTemplate:               template,
		EnvironmentID:                  envID,
		RunID:                          run.RunID,
		ScenarioVersion:                run.Case.Version,
		GroundTruthVersion:             gtVersion,
		ExpectedDecision:               run.Case.ExpectedDecision,
		Classification:                 plan.Classification,
		ExpectedClassification:         run.Case.ExpectedClassification,
		HumanApprovalRequired:          plan.HumanApprovalRequired,
		OracleResult:                   run.Oracle,
		DiagnosticContractVersion:      DiagnosticContractVersion,
		ExpectedOutcome:                expectedOutcome,
		ExpectedOutcomeContractVersion: expectedVersion,
		ExpectedOutcomeSource:          expectedSource,
		ObservedOutcome:                run.Oracle.Result,
		DiagnosticCompleted:            diagnosticCompletionValid(diag),
		DiagnosticCompletion:           json.RawMessage(append([]byte(nil), completionRaw...)),
		DiagnosticValidation:           diag,
		ScenarioManifestSHA256:         manifestHash,
		ScenarioManifest:               manifestRaw,
		SourceIDs:                      nonNilStrings(sourceIDs),
		EvidenceIDs:                    nonNilStrings(evidenceIDs),
		PromptEvidenceIDs:              nonNilStrings(promptEvidenceIDs(pkg)),
		GraphNodeIDs:                   nonNilStrings(nodeIDs),
		GraphEdgeIDs:                   nonNilStrings(edgeIDs),
		RawVerifierOutcomes:            rawOutcomes,
		EventSequence:                  eventSequence,
		JournalHeadHash:                head,
		JournalEventCount:              len(run.Events),
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func rejectedCaseFor(run *simulator.RunResult, expectedOutcome, expectedVersion, expectedSource string, completionRaw []byte, diag DiagnosticValidation) RejectedCase {
	reason := strings.TrimSpace(diag.FailureReason)
	if reason == "" {
		reason = "diagnostic validation failed"
	}
	out := RejectedCase{
		CaseID:                         run.Case.CaseID,
		ScenarioID:                     run.Case.ScenarioID,
		ExpectedOutcome:                expectedOutcome,
		ExpectedOutcomeContractVersion: expectedVersion,
		ExpectedOutcomeSource:          expectedSource,
		ObservedOutcome:                run.Oracle.Result,
		ExpectedClassification:         run.Case.ExpectedClassification,
		ExpectedDecision:               run.Case.ExpectedDecision,
		DiagnosticCompleted:            diagnosticCompletionValid(diag),
		DiagnosticValidation:           diag,
		RejectionReason:                reason,
	}
	if len(bytes.TrimSpace(completionRaw)) > 0 {
		out.DiagnosticCompletion = json.RawMessage(append([]byte(nil), completionRaw...))
	}
	return out
}

func sortedCountKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func countGroundTruth(gt []GroundTruthEntry, key func(GroundTruthEntry) string) map[string]int {
	out := map[string]int{}
	for _, g := range gt {
		out[key(g)]++
	}
	return out
}

// Generate runs every scenario case deterministically and writes
// train/validation/test JSONL, ground-truth provenance, manifest and data card.
func Generate(opts GenerateOptions) (*Manifest, error) {
	scenariosDir := opts.ScenariosDir
	if scenariosDir == "" {
		scenariosDir = "scenarios"
	}
	if strings.TrimSpace(opts.OutDir) == "" {
		return nil, errors.New("dataset: output directory is required")
	}
	version := opts.DatasetVersion
	if version == "" {
		version = DatasetVersionDefault
	}
	start := opts.StartTime
	if start.IsZero() {
		start = simulator.DefaultStartTime
	}
	var reg *scenario.Registry
	var err error
	if opts.ScenariosFS != nil {
		reg, err = scenario.LoadFS(opts.ScenariosFS, scenariosDir)
	} else {
		reg, err = scenario.LoadDir(scenariosDir)
	}
	if err != nil {
		return nil, err
	}
	cases := reg.Cases()
	if len(cases) == 0 {
		return nil, errors.New("dataset: no executable scenario cases found")
	}

	outputFiles := []string{"train.jsonl", "validation.jsonl", "test.jsonl", "ground-truth.jsonl", "manifest.json", "data-card.md"}
	for _, name := range outputFiles {
		if _, err := os.Stat(filepath.Join(opts.OutDir, name)); err == nil {
			return nil, fmt.Errorf("dataset: refusing to overwrite existing dataset file %s", filepath.Join(opts.OutDir, name))
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	if entries, err := os.ReadDir(opts.OutDir); err == nil && len(entries) > 0 {
		return nil, fmt.Errorf("dataset: output directory %s is not empty", opts.OutDir)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	var pending []pendingRow
	rejected := []RejectedCase{}
	for _, c := range cases {
		tmp, err := os.MkdirTemp("", "drevk-dataset-run-")
		if err != nil {
			return nil, err
		}
		runDir := filepath.Join(tmp, "run")
		run, err := simulator.Run(simulator.RunOptions{
			ScenariosDir: scenariosDir,
			ScenariosFS:  opts.ScenariosFS,
			CaseID:       c.CaseID,
			OutDir:       runDir,
			RunID:        "run-" + c.CaseID,
			Lab:          simulator.NewEmbeddedLab(),
			StartTime:    start,
		})
		_ = os.RemoveAll(tmp)
		if err != nil {
			return nil, fmt.Errorf("dataset: run %s: %w", c.CaseID, err)
		}
		if run.Case.ExpectedClassification == "" {
			return nil, fmt.Errorf("dataset: %s: missing expected classification", c.CaseID)
		}
		pkg, err := BuildPrompt(run)
		if err != nil {
			return nil, fmt.Errorf("dataset: %s: build prompt: %w", c.CaseID, err)
		}
		plan, err := BuildPlan(run, pkg)
		if err != nil {
			return nil, fmt.Errorf("dataset: %s: build plan: %w", c.CaseID, err)
		}
		promptStr, err := marshalPrompt(pkg)
		if err != nil {
			return nil, err
		}
		completionBytes, err := canonical.JSON(plan)
		if err != nil {
			return nil, err
		}
		manifestRaw, manifestHash, err := manifestHashOf(run.Case)
		if err != nil {
			return nil, err
		}
		expectedOutcome, expectedVersion, expectedSource := ContractForCase(run.Case)
		diag := EvaluateDiagnostic(DiagnosticSubject{
			Case:                           run.Case,
			Oracle:                         run.Oracle,
			Plan:                           plan,
			Prompt:                         pkg,
			Completion:                     completionBytes,
			Events:                         diagnosticEventsFromRun(run),
			ExpectedOutcome:                expectedOutcome,
			ExpectedOutcomeContractVersion: expectedVersion,
			ExpectedOutcomeSource:          expectedSource,
			ObservedOutcome:                run.Oracle.Result,
			ExpectedClassification:         run.Case.ExpectedClassification,
			ExpectedDecision:               run.Case.ExpectedDecision,
		})
		if !diag.Valid {
			rejected = append(rejected, rejectedCaseFor(run, expectedOutcome, expectedVersion, expectedSource, completionBytes, diag))
			continue
		}
		envID := fmt.Sprintf("%s/%s/%s", run.Lab, run.Case.ScenarioID, manifestHash[:12])
		template := run.Case.CaseID
		groupKey := NearDuplicateTemplateKey(template)
		gtRef := GroundTruthRefPrefix + c.CaseID
		rec := Record{
			Prompt:           promptStr,
			Completion:       string(completionBytes),
			CaseID:           c.CaseID,
			ScenarioFamily:   c.ScenarioID,
			ScenarioTemplate: template,
			EnvironmentID:    envID,
			GroundTruthRef:   gtRef,
		}
		gt := buildGroundTruth(run, pkg, "", groupKey, template, envID, gtRef, plan, manifestRaw, manifestHash, expectedOutcome, expectedVersion, expectedSource, completionBytes, diag)
		pending = append(pending, pendingRow{
			record:          rec,
			groundTruth:     gt,
			groupKey:        groupKey,
			promptBytes:     []byte(promptStr),
			completionBytes: completionBytes,
		})
	}
	sort.Slice(rejected, func(i, j int) bool { return rejected[i].CaseID < rejected[j].CaseID })

	// Deterministic family-aware split with the sealed baseline contract:
	// - the two frozen baseline cases are pinned to the sealed test split and
	//   are never mixed with new cases;
	// - every other scenario family is assigned whole-family to train or
	//   validation in SHA-256 order, so S5 and all other families never span
	//   splits and no new family enters the sealed test split.
	pinned := map[string]bool{}
	for _, id := range BaselineSealedTestCases {
		pinned[id] = true
	}
	splitRows := map[string][]pendingRow{"train": {}, "validation": {}, "test": {}}
	familyRows := map[string][]int{}
	pinnedFound := map[string]bool{}
	for i, p := range pending {
		if pinned[p.record.CaseID] {
			pinnedFound[p.record.CaseID] = true
			p.groundTruth.Split = "test"
			splitRows["test"] = append(splitRows["test"], p)
			continue
		}
		familyRows[p.record.ScenarioFamily] = append(familyRows[p.record.ScenarioFamily], i)
	}
	for _, id := range BaselineSealedTestCases {
		if !pinnedFound[id] {
			return nil, fmt.Errorf("dataset: sealed baseline test case %q was not emitted; refusing to alter the sealed test split", id)
		}
	}
	familyKeys := make([]string, 0, len(familyRows))
	for key := range familyRows {
		familyKeys = append(familyKeys, key)
	}
	sort.Slice(familyKeys, func(i, j int) bool {
		hi := sha256HexBytes([]byte(familyKeys[i]))
		hj := sha256HexBytes([]byte(familyKeys[j]))
		if hi == hj {
			return familyKeys[i] < familyKeys[j]
		}
		return hi < hj
	})
	nVal := len(familyKeys) * 15 / 100
	if nVal < 1 && len(familyKeys) >= 2 {
		nVal = 1
	}
	nTrain := len(familyKeys) - nVal
	if nTrain < 0 {
		nTrain = 0
	}
	for idx, key := range familyKeys {
		split := "train"
		if idx >= nTrain {
			split = "validation"
		}
		for _, rowIdx := range familyRows[key] {
			p := pending[rowIdx]
			p.groundTruth.Split = split
			splitRows[split] = append(splitRows[split], p)
		}
	}
	for split := range splitRows {
		sort.Slice(splitRows[split], func(i, j int) bool {
			return splitRows[split][i].record.CaseID < splitRows[split][j].record.CaseID
		})
	}
	wantTest := append([]string(nil), BaselineSealedTestCases...)
	sort.Strings(wantTest)
	if len(splitRows["test"]) != len(wantTest) {
		return nil, fmt.Errorf("dataset: sealed test split has %d rows, want %d baseline cases", len(splitRows["test"]), len(wantTest))
	}
	for i, want := range wantTest {
		if splitRows["test"][i].record.CaseID != want {
			return nil, fmt.Errorf("dataset: sealed test split row %d is %q, want %q", i, splitRows["test"][i].record.CaseID, want)
		}
	}

	filesContent := map[string][]byte{}
	manifest := &Manifest{
		SchemaVersion:             DatasetManifestSchemaVersion,
		DatasetName:               DatasetName,
		DatasetVersion:            version,
		GeneratorVersion:          GeneratorVersion,
		GroundTruthVersion:        GroundTruthVersion,
		DiagnosticContractVersion: DiagnosticContractVersion,
		GeneratedAt:               start.UTC().Format(time.RFC3339),
		SplitCounts:               map[string]int{"train": len(splitRows["train"]), "validation": len(splitRows["validation"]), "test": len(splitRows["test"])},
		SplitStrategy: SplitStrategy{
			Method:                "deterministic-family-aware-group-assignment-with-frozen-sealed-test",
			GroupKey:              "scenario_family for non-sealed cases; baseline sealed test cases pinned separately",
			Ratio:                 "remaining families: deterministic hash ordering with validation floor of one family (15% rounded up); sealed test fixed at baseline 2 rows",
			TemplateNormalization: "NearDuplicateTemplateKey strips trailing -vN/-variantN/-seedN/-NN suffixes",
		},
		SealedSplits:               []string{"test"},
		SealedTestCases:            append([]string(nil), BaselineSealedTestCases...),
		RejectedCases:              rejected,
		RejectedCount:              len(rejected),
		Files:                      map[string]string{},
		Cases:                      []ManifestCase{},
		DiagnosticValidationCounts: map[string]int{"valid": 0, "invalid": 0},
	}
	allGroundTruth := []GroundTruthEntry{}
	for _, split := range []string{"train", "validation", "test"} {
		var buf bytes.Buffer
		for _, p := range splitRows[split] {
			line, err := json.Marshal(p.record)
			if err != nil {
				return nil, err
			}
			buf.Write(line)
			buf.WriteByte('\n')
			allGroundTruth = append(allGroundTruth, p.groundTruth)
			manifest.Cases = append(manifest.Cases, ManifestCase{
				CaseID:                 p.record.CaseID,
				ScenarioFamily:         p.record.ScenarioFamily,
				ScenarioTemplate:       p.record.ScenarioTemplate,
				EnvironmentID:          p.record.EnvironmentID,
				Split:                  split,
				GroundTruthRef:         p.record.GroundTruthRef,
				ScenarioManifestSHA256: p.groundTruth.ScenarioManifestSHA256,
				PromptSHA256:           sha256HexBytes(p.promptBytes),
				CompletionSHA256:       sha256HexBytes(p.completionBytes),
			})
		}
		manifest.RowCount += len(splitRows[split])
		filesContent[split+".jsonl"] = buf.Bytes()
	}
	for _, p := range pending {
		if p.groundTruth.DiagnosticValidation.Valid {
			manifest.DiagnosticValidationCounts["valid"]++
		} else {
			manifest.DiagnosticValidationCounts["invalid"]++
		}
	}
	for _, r := range rejected {
		if r.DiagnosticValidation.Valid {
			manifest.DiagnosticValidationCounts["valid"]++
		} else {
			manifest.DiagnosticValidationCounts["invalid"]++
		}
	}
	sort.Slice(allGroundTruth, func(i, j int) bool { return allGroundTruth[i].CaseID < allGroundTruth[j].CaseID })
	sort.Slice(manifest.Cases, func(i, j int) bool { return manifest.Cases[i].CaseID < manifest.Cases[j].CaseID })
	manifest.FamilyCounts = countGroundTruth(allGroundTruth, func(g GroundTruthEntry) string { return g.ScenarioFamily })
	manifest.ClassificationCounts = countGroundTruth(allGroundTruth, func(g GroundTruthEntry) string { return g.Classification })
	manifest.ExpectedOutcomeCounts = countGroundTruth(allGroundTruth, func(g GroundTruthEntry) string { return g.ExpectedOutcome })
	manifest.ObservedOutcomeCounts = countGroundTruth(allGroundTruth, func(g GroundTruthEntry) string { return g.ObservedOutcome })
	manifest.KnownLimitations = datasetLimitations(manifest)

	var gtBuf bytes.Buffer
	for _, gt := range allGroundTruth {
		line, err := json.Marshal(gt)
		if err != nil {
			return nil, err
		}
		gtBuf.Write(line)
		gtBuf.WriteByte('\n')
	}
	filesContent["ground-truth.jsonl"] = gtBuf.Bytes()
	filesContent["data-card.md"] = []byte(renderDataCard(manifest, allGroundTruth))
	for name, content := range filesContent {
		manifest.Files[name] = sha256HexBytes(content)
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	manifestBytes = append(manifestBytes, '\n')

	if err := os.MkdirAll(opts.OutDir, 0o750); err != nil {
		return nil, err
	}
	for name, content := range filesContent {
		mode := os.FileMode(0o640)
		if name == "test.jsonl" {
			mode = 0o600
		}
		if err := os.WriteFile(filepath.Join(opts.OutDir, name), content, mode); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(filepath.Join(opts.OutDir, "manifest.json"), manifestBytes, 0o640); err != nil {
		return nil, err
	}
	return manifest, nil
}

func renderDataCard(m *Manifest, gt []GroundTruthEntry) string {
	var b strings.Builder
	familyCounts := map[string]int{}
	classCounts := map[string]int{}
	expectedCounts := map[string]int{}
	observedCounts := map[string]int{}
	for _, g := range gt {
		familyCounts[g.ScenarioFamily]++
		classCounts[g.Classification]++
		expectedCounts[g.ExpectedOutcome]++
		observedCounts[g.ObservedOutcome]++
	}
	writeCounts := func(title string, counts map[string]int) {
		keys := sortedCountKeys(counts)
		fmt.Fprintf(&b, "| %s | Rows |\n|---|---:|\n", title)
		for _, k := range keys {
			fmt.Fprintf(&b, "| %s | %d |\n", k, counts[k])
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "# %s Data Card\n\n", m.DatasetName)
	fmt.Fprintf(&b, "Dataset version: `%s`  \nGenerator: `%s`  \nGround truth: `%s`  \nDiagnostic contract: `%s`  \nRows: **%d** accepted (%d rejected)  \nSealed test cases: `%s`\n\n", m.DatasetVersion, m.GeneratorVersion, m.GroundTruthVersion, m.DiagnosticContractVersion, m.RowCount, m.RejectedCount, strings.Join(m.SealedTestCases, "`, `"))
	b.WriteString("## Source\n\n")
	b.WriteString("All rows are synthetic and come from DREVK's own deterministic local simulator fixtures. No real customer data, production telemetry, external targets or third-party incident logs are included. Source provenance for each row (source refs, scratch evidence IDs, graph IDs, raw verifier outcomes, event sequence and the exact scenario manifest) is captured in `ground-truth.jsonl`.\n\n")
	b.WriteString("## Generation\n\n")
	b.WriteString("Each row is produced by running one scenario case in the in-process embedded deterministic lab with a fixed logical clock and deterministic seed. A local hash-chained evidence journal records events. The deterministic oracle evaluates every assertion with no LLM judge. Expected outcomes are declared in versioned scenario metadata (`drevk.expected-outcome.v1`) or explicitly handled through the versioned legacy default (`drevk.legacy-outcome.v1`, which authorizes only PASS or NEEDS_HUMAN_REVIEW and never FAIL). Each case is independently validated for expected/observed outcome matching, oracle consistency, classification/decision contract, evidence references, recommendation safety, unauthorized execution or invalid recovery path and diagnostic completion. Valid adverse (FAIL) diagnostics are emitted with explicit expected/observed outcomes; cases failing validation are listed in `manifest.rejected_cases` with exact reasons. The `prompt` is an inference-safe normalized evidence package with case/scenario identifiers scrubbed; the `completion` is generated by deterministic scenario templates into the `dre-v1` plan contract. Both are validated by the dataset validator before use.\n\n")
	b.WriteString("## Scenario coverage\n\n")
	writeCounts("Scenario family", familyCounts)
	writeCounts("Classification", classCounts)
	writeCounts("Expected outcome", expectedCounts)
	writeCounts("Observed outcome", observedCounts)
	if len(m.RejectedCases) > 0 {
		b.WriteString("### Rejected cases\n\n| Case | Reason |\n|---|---|\n")
		for _, r := range m.RejectedCases {
			fmt.Fprintf(&b, "| %s | %s |\n", r.CaseID, strings.ReplaceAll(r.RejectionReason, "|", "\\|"))
		}
		b.WriteString("\n")
	}
	b.WriteString("## Split\n\n")
	b.WriteString("Splits are deterministic and family-aware. The two baseline sealed test cases (`test.jsonl`) are frozen and remain byte-identical to the pre-M4 baseline; no new or S5 case enters test. All remaining non-sealed cases of each scenario family are assigned together to train or validation in SHA-256 family-key order. The only family-boundary exception is the frozen sealed test pair: s1-c1-benign and s2-c4-missing-provenance stay in test while the rest of their families stay in train, because the sealed two-row test split cannot change. S3 is wholly in validation; S4 and S5 are wholly in train. Exact, near-duplicate template and environment collisions across splits fail validation. The final test split is **sealed** (`test.jsonl`): keep it out of training, prompt tuning, Invent, Adaptive Data and AutoScientist. `ground-truth.jsonl` also contains sealed test metadata and must not be uploaded.\n\n")
	writeCounts("Split", m.SplitCounts)
	b.WriteString("## Privacy and redaction\n\n")
	b.WriteString("Fixtures are synthetic. The validator scans prompts and completions for common secret patterns and rejects leaks of expected labels or case metadata into prompts. Public verification keys and synthetic digests are test-only fixtures, not secrets. No private keys are stored in scenario fixtures.\n\n")
	b.WriteString("## Licences\n\n")
	b.WriteString("No final dataset licence has been selected yet. See `LICENSE-NOTE.md` and `datasets/SOURCES.md`; do not redistribute before reviewing dependency and base-model terms.\n\n")
	b.WriteString("## Intended use\n\n")
	b.WriteString("Supervised fine-tuning and benchmark construction for evidence-grounded defensive incident-to-rehearsal planning under the `dre-v1` output contract. Model outputs remain untrusted and must pass schema, evidence, graph and action validators plus the sandbox oracle; deterministic verifier performance must be reported separately from model metrics.\n\n")
	b.WriteString("## Known limitations\n\n")
	for _, lim := range m.KnownLimitations {
		fmt.Fprintf(&b, "- %s\n", lim)
	}
	return b.String()
}
