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

	"github.com/drevk/drevk/internal/canonical"
	"github.com/drevk/drevk/internal/oracle"
	"github.com/drevk/drevk/internal/scenario"
	"github.com/drevk/drevk/internal/simulator"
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

var datasetLimitations = []string{
	"Dataset currently contains only the deterministic simulator scenario cases implemented in this repository; the illustrative 2,400-row target in docs/08-dataset-specification.md is not met. Current row count is 17 (13 train, 2 validation, 2 test).",
	"4 of 21 scenario cases are excluded because their deterministic oracle result is FAIL (s4-c2-shared-dependency-path, s4-c3-data-integrity-mismatch, s4-c4-invalid-recovery-provenance, s4-c6-policy-network-timing-breach); they are recorded in manifest skipped_cases.",
	"All events, artifacts, keys, network observations and recovery measurements are synthetic fixtures; no production infrastructure, customer data or external targets were used.",
	"Runs used the in-process embedded deterministic lab; Docker Compose runtime isolation, the Cosign CLI and OPA were not exercised.",
	"This dataset is not a substitute for independent human review of ambiguous or compound incidents.",
	"The final test split is sealed: do not upload it to Adaption or use it for training, prompt tuning or model selection.",
	"A final dataset licence has not been selected; see LICENSE-NOTE.md and datasets/SOURCES.md before redistribution.",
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

func buildGroundTruth(run *simulator.RunResult, pkg PromptPackage, split, groupKey, template, envID, gtRef string, plan Plan, manifestRaw json.RawMessage, manifestHash string) GroundTruthEntry {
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
		GroundTruthRef:         gtRef,
		Split:                  split,
		CaseID:                 run.Case.CaseID,
		ScenarioID:             run.Case.ScenarioID,
		ScenarioFamily:         run.Case.ScenarioID,
		ScenarioTemplate:       template,
		EnvironmentID:          envID,
		RunID:                  run.RunID,
		ScenarioVersion:        run.Case.Version,
		GroundTruthVersion:     gtVersion,
		ExpectedDecision:       run.Case.ExpectedDecision,
		Classification:         plan.Classification,
		HumanApprovalRequired:  plan.HumanApprovalRequired,
		OracleResult:           run.Oracle,
		ScenarioManifestSHA256: manifestHash,
		ScenarioManifest:       manifestRaw,
		SourceIDs:              nonNilStrings(sourceIDs),
		EvidenceIDs:            nonNilStrings(evidenceIDs),
		PromptEvidenceIDs:      nonNilStrings(promptEvidenceIDs(pkg)),
		GraphNodeIDs:           nonNilStrings(nodeIDs),
		GraphEdgeIDs:           nonNilStrings(edgeIDs),
		RawVerifierOutcomes:    rawOutcomes,
		EventSequence:          eventSequence,
		JournalHeadHash:        head,
		JournalEventCount:      len(run.Events),
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func oracleAcceptable(res oracle.Result) error {
	switch res.Result {
	case oracle.Pass, oracle.NeedsHumanReview:
	default:
		return fmt.Errorf("oracle result %s is not usable for training (summary: %s)", res.Result, res.Summary)
	}
	for _, a := range res.Assertions {
		if !a.Passed {
			return fmt.Errorf("oracle assertion %q failed: expected=%s actual=%s", a.ID, a.Expected, a.Actual)
		}
	}
	return nil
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
	reg, err := scenario.LoadDir(scenariosDir)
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
	var skippedCases []string
	for _, c := range cases {
		tmp, err := os.MkdirTemp("", "drevk-dataset-run-")
		if err != nil {
			return nil, err
		}
		runDir := filepath.Join(tmp, "run")
		run, err := simulator.Run(simulator.RunOptions{
			ScenariosDir: scenariosDir,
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
		if err := oracleAcceptable(run.Oracle); err != nil {
			// Skip cases whose oracle returns FAIL: they are not usable for
			// training data. Fail closed per case, not for the whole dataset.
			skippedCases = append(skippedCases, c.CaseID)
			continue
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
		gt := buildGroundTruth(run, pkg, "", groupKey, template, envID, gtRef, plan, manifestRaw, manifestHash)
		pending = append(pending, pendingRow{
			record:          rec,
			groundTruth:     gt,
			groupKey:        groupKey,
			promptBytes:     []byte(promptStr),
			completionBytes: completionBytes,
		})
	}

	// Deterministic leakage-safe split: group by near-duplicate template key,
	// order groups by SHA-256 of the key, then assign 70/15/15.
	groupKeys := make([]string, 0)
	seenGroups := map[string]bool{}
	for _, p := range pending {
		if !seenGroups[p.groupKey] {
			seenGroups[p.groupKey] = true
			groupKeys = append(groupKeys, p.groupKey)
		}
	}
	sort.Slice(groupKeys, func(i, j int) bool {
		hi := sha256HexBytes([]byte(groupKeys[i]))
		hj := sha256HexBytes([]byte(groupKeys[j]))
		if hi == hj {
			return groupKeys[i] < groupKeys[j]
		}
		return hi < hj
	})
	n := len(groupKeys)
	nVal := n * 15 / 100
	nTest := n * 15 / 100
	if n >= 3 {
		if nVal < 1 {
			nVal = 1
		}
		if nTest < 1 {
			nTest = 1
		}
		if nVal+nTest >= n {
			nVal, nTest = 1, 1
		}
	}
	nTrain := n - nVal - nTest
	if n < 3 {
		nVal, nTest, nTrain = 0, 0, n
	}
	splitByGroup := map[string]string{}
	for i, key := range groupKeys {
		switch {
		case i < nTrain:
			splitByGroup[key] = "train"
		case i < nTrain+nVal:
			splitByGroup[key] = "validation"
		default:
			splitByGroup[key] = "test"
		}
	}

	splitRows := map[string][]pendingRow{"train": {}, "validation": {}, "test": {}}
	for _, p := range pending {
		split := splitByGroup[p.groupKey]
		p.groundTruth.Split = split
		splitRows[split] = append(splitRows[split], p)
	}
	for _, split := range []string{"train", "validation", "test"} {
		sort.Slice(splitRows[split], func(i, j int) bool {
			return splitRows[split][i].record.CaseID < splitRows[split][j].record.CaseID
		})
	}

	filesContent := map[string][]byte{}
	manifest := &Manifest{
		SchemaVersion:      DatasetManifestSchemaVersion,
		DatasetName:        DatasetName,
		DatasetVersion:     version,
		GeneratorVersion:   GeneratorVersion,
		GroundTruthVersion: GroundTruthVersion,
		GeneratedAt:        start.UTC().Format(time.RFC3339),
		SplitCounts:        map[string]int{"train": len(splitRows["train"]), "validation": len(splitRows["validation"]), "test": len(splitRows["test"])},
		SplitStrategy: SplitStrategy{
			Method:                "deterministic-hash-ordered-group-assignment",
			GroupKey:              "near-duplicate scenario template key (scenario cases are fixture-bound and environment IDs are derived from manifest hashes)",
			Ratio:                 "70/15/15 train/validation/test",
			TemplateNormalization: "NearDuplicateTemplateKey strips trailing -vN/-variantN/-seedN/-NN suffixes",
		},
		SealedSplits:     []string{"test"},
		Files:            map[string]string{},
		Cases:            []ManifestCase{},
		SkippedCases:     skippedCases,
		KnownLimitations: append([]string(nil), datasetLimitations...),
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
	sort.Slice(allGroundTruth, func(i, j int) bool { return allGroundTruth[i].CaseID < allGroundTruth[j].CaseID })
	sort.Slice(manifest.Cases, func(i, j int) bool { return manifest.Cases[i].CaseID < manifest.Cases[j].CaseID })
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
	for _, g := range gt {
		familyCounts[g.ScenarioFamily]++
		classCounts[g.Classification]++
	}
	writeCounts := func(title string, counts map[string]int) {
		keys := make([]string, 0, len(counts))
		for k := range counts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprintf(&b, "| %s | Rows |\n|---|---:|\n", title)
		for _, k := range keys {
			fmt.Fprintf(&b, "| %s | %d |\n", k, counts[k])
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "# %s Data Card\n\n", m.DatasetName)
	fmt.Fprintf(&b, "Dataset version: `%s`  \nGenerator: `%s`  \nGround truth: `%s`  \nRows: **%d**\n\n", m.DatasetVersion, m.GeneratorVersion, m.GroundTruthVersion, m.RowCount)
	b.WriteString("## Source\n\n")
	b.WriteString("All rows are synthetic and come from DREVK's own deterministic local simulator fixtures. No real customer data, production telemetry, external targets or third-party incident logs are included. Source provenance for each row (source refs, scratch evidence IDs, graph IDs, raw verifier outcomes, event sequence and the exact scenario manifest) is captured in `ground-truth.jsonl`.\n\n")
	b.WriteString("## Generation\n\n")
	b.WriteString("Each row is produced by running one scenario case in the in-process embedded deterministic lab with a fixed logical clock and deterministic seed. A local hash-chained evidence journal records events. The deterministic oracle evaluates every assertion with no LLM judge; rows are emitted only when the oracle returns `PASS` or `NEEDS_HUMAN_REVIEW` with all assertions passed. The `prompt` is an inference-safe normalized evidence package with case/scenario identifiers scrubbed; the `completion` is generated by deterministic scenario templates into the `dre-v1` plan contract. Both are validated by the dataset validator before use.\n\n")
	b.WriteString("## Scenario coverage\n\n")
	writeCounts("Scenario family", familyCounts)
	writeCounts("Classification", classCounts)
	b.WriteString("## Split\n\n")
	b.WriteString("Splits are deterministic and grouped by near-duplicate scenario template key, ordered by SHA-256 of the group key, at 70/15/15 train/validation/test. Exact, near-duplicate template and environment collisions across splits fail validation. The final test split is **sealed** (`test.jsonl`): keep it out of training, prompt tuning, Invent, Adaptive Data and AutoScientist. `ground-truth.jsonl` also contains sealed test metadata and must not be uploaded.\n\n")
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
