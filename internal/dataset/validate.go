package dataset

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/drevk/drevk/internal/canonical"
	"github.com/drevk/drevk/internal/scenario"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// ValidationError reports one or more strict dataset validation failures.
type ValidationError struct {
	Issues []string
}

func (e *ValidationError) Error() string {
	return strings.Join(e.Issues, "; ")
}

type validator struct {
	opts       ValidateOptions
	planSchema *jsonschema.Schema
	recSchema  *jsonschema.Schema
	issues     []string
	audit      LeakageAudit
	report     *ValidationReport

	seenCaseIDs   map[string]string
	caseSplit     map[string]string
	seenPrompts   map[string]string
	templateSplit map[string]map[string]bool
	nearSplit     map[string]map[string]bool
	envSplit      map[string]map[string]bool
}

func (v *validator) issue(format string, args ...any) {
	v.issues = append(v.issues, fmt.Sprintf(format, args...))
}

func compileSchema(path string) (*jsonschema.Schema, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	c := jsonschema.NewCompiler()
	if err := c.AddResource(name, doc); err != nil {
		return nil, err
	}
	return c.Compile(name)
}

func validateAgainstSchema(sch *jsonschema.Schema, raw []byte) error {
	val, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	return sch.Validate(val)
}

// ValidateDir runs strict JSON, schema, reference, label, secret, provenance,
// duplicate, leakage and split-collision checks over a generated dataset.
func ValidateDir(opts ValidateOptions) (*ValidationReport, error) {
	if strings.TrimSpace(opts.Dir) == "" {
		return nil, errors.New("dataset: validation directory is required")
	}
	if opts.PlanSchemaPath == "" || opts.RecordSchemaPath == "" {
		return nil, errors.New("dataset: plan and record schema paths are required")
	}
	planSchema, err := compileSchema(opts.PlanSchemaPath)
	if err != nil {
		return nil, fmt.Errorf("dataset: compile plan schema: %w", err)
	}
	recSchema, err := compileSchema(opts.RecordSchemaPath)
	if err != nil {
		return nil, fmt.Errorf("dataset: compile record schema: %w", err)
	}
	v := &validator{
		opts:          opts,
		planSchema:    planSchema,
		recSchema:     recSchema,
		seenCaseIDs:   map[string]string{},
		caseSplit:     map[string]string{},
		seenPrompts:   map[string]string{},
		templateSplit: map[string]map[string]bool{},
		nearSplit:     map[string]map[string]bool{},
		envSplit:      map[string]map[string]bool{},
		report: &ValidationReport{
			SplitCounts:          map[string]int{},
			FamilyCounts:         map[string]int{},
			ClassificationCounts: map[string]int{},
		},
	}

	// Manifest.
	manifestPath := filepath.Join(opts.Dir, "manifest.json")
	manifestRaw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("[manifest] read manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return nil, fmt.Errorf("[manifest] decode manifest: %w", err)
	}
	if manifest.SchemaVersion != DatasetManifestSchemaVersion {
		v.issue("[manifest] schema_version=%q want %q", manifest.SchemaVersion, DatasetManifestSchemaVersion)
	}
	if manifest.DatasetName != DatasetName {
		v.issue("[manifest] dataset_name=%q want %q", manifest.DatasetName, DatasetName)
	}
	sealedTest := false
	for _, s := range manifest.SealedSplits {
		if s == "test" {
			sealedTest = true
		}
	}
	if !sealedTest {
		v.issue("[manifest] test split must be sealed")
	}

	// File checksums.
	expectedFiles := []string{"train.jsonl", "validation.jsonl", "test.jsonl", "ground-truth.jsonl", "data-card.md"}
	fileBytes := map[string][]byte{}
	for _, name := range expectedFiles {
		raw, err := os.ReadFile(filepath.Join(opts.Dir, name))
		if err != nil {
			v.issue("[manifest] missing required file %s: %v", name, err)
			continue
		}
		fileBytes[name] = raw
		want, ok := manifest.Files[name]
		if !ok {
			v.issue("[manifest] files map missing %s", name)
			continue
		}
		if got := sha256HexBytes(raw); got != want {
			v.issue("[manifest-hash] %s sha256=%s manifest=%s", name, got, want)
		}
	}
	if len(fileBytes["data-card.md"]) == 0 {
		v.issue("[manifest] data-card.md is missing or empty")
	} else {
		card := string(fileBytes["data-card.md"])
		for _, heading := range []string{"## Source", "## Generation", "## Scenario coverage", "## Split", "## Privacy", "## Licences", "## Intended use", "## Known limitations"} {
			if !strings.Contains(card, heading) {
				v.issue("[manifest] data-card.md missing section %q", heading)
			}
		}
	}

	// Ground truth sidecar.
	gtByRef := map[string]GroundTruthEntry{}
	gtRaw, ok := fileBytes["ground-truth.jsonl"]
	if !ok {
		v.issue("[ground-truth] missing ground-truth.jsonl")
	} else {
		scanner := bufio.NewScanner(bytes.NewReader(gtRaw))
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var gt GroundTruthEntry
			if err := json.Unmarshal([]byte(line), &gt); err != nil {
				v.issue("[ground-truth] decode JSONL: %v", err)
				continue
			}
			v.validateGroundTruth(gt, gtByRef)
			if gt.GroundTruthRef != "" {
				gtByRef[gt.GroundTruthRef] = gt
			}
		}
		if err := scanner.Err(); err != nil {
			v.issue("[ground-truth] scan: %v", err)
		}
	}

	// Splits.
	manifestCases := map[string]ManifestCase{}
	for _, c := range manifest.Cases {
		manifestCases[c.CaseID] = c
	}
	recordsByCase := map[string]Record{}
	for _, split := range []string{"train", "validation", "test"} {
		raw, ok := fileBytes[split+".jsonl"]
		if !ok {
			continue
		}
		rows := splitLines(raw)
		if len(rows) == 0 {
			v.issue("[split] %s split is empty", split)
		}
		for lineNo, line := range rows {
			loc := fmt.Sprintf("%s.jsonl:%d", split, lineNo+1)
			v.validateRow(loc, split, line, gtByRef, recordsByCase)
		}
	}

	// Split collision checks.
	for key, splits := range v.templateSplit {
		if len(splits) > 1 {
			v.audit.SplitCollisions++
			v.issue("[split-collision] scenario_template %q appears in splits %s", key, splitNames(splits))
		}
	}
	for key, splits := range v.envSplit {
		if len(splits) > 1 {
			v.audit.SplitCollisions++
			v.issue("[split-collision] environment_id %q appears in splits %s", key, splitNames(splits))
		}
	}
	for key, splits := range v.nearSplit {
		if len(splits) > 1 {
			v.audit.SplitCollisions++
			v.audit.NearDuplicateCollisions++
			v.issue("[split-collision] near-duplicate scenario template key %q appears in splits %s [near-duplicate]", key, splitNames(splits))
		}
	}
	v.audit.CheckedRows = v.report.RowCount
	v.audit.Passed = v.audit.ExactDuplicatePrompts == 0 && v.audit.SplitCollisions == 0 && v.audit.NearDuplicateCollisions == 0 && v.audit.SecretHits == 0 && v.audit.LabelLeaks == 0
	v.report.LeakageAudit = v.audit

	if manifest.RowCount != v.report.RowCount {
		v.issue("[manifest] row_count=%d actual=%d", manifest.RowCount, v.report.RowCount)
	}
	for _, split := range []string{"train", "validation", "test"} {
		if manifest.SplitCounts[split] != v.report.SplitCounts[split] {
			v.issue("[manifest] split_counts[%s]=%d actual=%d", split, manifest.SplitCounts[split], v.report.SplitCounts[split])
		}
	}
	for caseID, rec := range recordsByCase {
		mc, ok := manifestCases[caseID]
		if !ok {
			v.issue("[manifest] case %s missing from manifest cases", caseID)
			continue
		}
		if mc.ScenarioFamily != rec.ScenarioFamily || mc.ScenarioTemplate != rec.ScenarioTemplate || mc.EnvironmentID != rec.EnvironmentID || mc.GroundTruthRef != rec.GroundTruthRef {
			v.issue("[manifest] case %s metadata mismatch with manifest", caseID)
		}
		if mc.PromptSHA256 != sha256HexBytes([]byte(rec.Prompt)) || mc.CompletionSHA256 != sha256HexBytes([]byte(rec.Completion)) {
			v.issue("[manifest] case %s prompt/completion hash mismatch", caseID)
		}
		if mc.Split != v.splitOfCase(caseID) {
			v.issue("[manifest] case %s split mismatch with manifest", caseID)
		}
	}
	for caseID := range manifestCases {
		if _, ok := recordsByCase[caseID]; !ok {
			v.issue("[manifest] manifest case %s has no dataset row", caseID)
		}
	}

	v.report.Issues = append([]string(nil), v.issues...)
	v.report.Valid = len(v.issues) == 0
	if len(v.issues) > 0 {
		return v.report, &ValidationError{Issues: append([]string(nil), v.issues...)}
	}
	return v.report, nil
}

func splitLines(raw []byte) []string {
	lines := strings.Split(string(raw), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

func splitNames(set map[string]bool) string {
	names := make([]string, 0, len(set))
	for s := range set {
		names = append(names, s)
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

func (v *validator) splitOfCase(caseID string) string {
	return v.caseSplit[caseID]
}

func (v *validator) validateGroundTruth(gt GroundTruthEntry, seen map[string]GroundTruthEntry) {
	if gt.GroundTruthRef == "" || !strings.HasPrefix(gt.GroundTruthRef, GroundTruthRefPrefix) || gt.GroundTruthRef != GroundTruthRefPrefix+gt.CaseID {
		v.issue("[ground-truth] invalid ground_truth_ref %q for case %q", gt.GroundTruthRef, gt.CaseID)
	}
	if _, dup := seen[gt.GroundTruthRef]; dup {
		v.issue("[ground-truth] duplicate ground_truth_ref %q", gt.GroundTruthRef)
	}
	if gt.CaseID == "" || gt.ScenarioID == "" || gt.ScenarioFamily == "" || gt.ScenarioTemplate == "" || gt.EnvironmentID == "" {
		v.issue("[ground-truth] %s missing required metadata", gt.GroundTruthRef)
	}
	if !allowedClassificationSet[gt.Classification] {
		v.issue("[ground-truth] %s unsupported classification %q", gt.GroundTruthRef, gt.Classification)
	}
	if gt.ExpectedDecision == "" {
		v.issue("[ground-truth] %s missing expected_decision", gt.GroundTruthRef)
	}
	if gt.GroundTruthVersion != GroundTruthVersion {
		v.issue("[ground-truth] %s ground_truth_version=%q", gt.GroundTruthRef, gt.GroundTruthVersion)
	}
	if gt.OracleResult.Result != "PASS" && gt.OracleResult.Result != "NEEDS_HUMAN_REVIEW" {
		v.issue("[ground-truth] %s oracle result %q is not trainable", gt.GroundTruthRef, gt.OracleResult.Result)
	}
	if len(gt.OracleResult.Assertions) == 0 {
		v.issue("[ground-truth] %s oracle has no assertions", gt.GroundTruthRef)
	}
	for _, a := range gt.OracleResult.Assertions {
		if !a.Passed {
			v.issue("[ground-truth] %s oracle assertion %q failed", gt.GroundTruthRef, a.ID)
		}
	}
	if len(gt.ScenarioManifest) == 0 {
		v.issue("[ground-truth] %s missing scenario_manifest", gt.GroundTruthRef)
	} else {
		var manifest scenario.Manifest
		if err := json.Unmarshal(gt.ScenarioManifest, &manifest); err != nil {
			v.issue("[ground-truth] %s scenario_manifest invalid JSON: %v", gt.GroundTruthRef, err)
		} else {
			hash, err := canonical.SHA256JSON(manifest)
			if err != nil || hash != gt.ScenarioManifestSHA256 {
				v.issue("[ground-truth] %s scenario_manifest_sha256 mismatch", gt.GroundTruthRef)
			}
			if !canonical.ValidSHA256(gt.ScenarioManifestSHA256) {
				v.issue("[ground-truth] %s malformed scenario_manifest_sha256", gt.GroundTruthRef)
			}
			if manifest.Parameters.Artifact != nil && len(gt.RawVerifierOutcomes) == 0 {
				v.issue("[ground-truth] %s artifact case missing raw_verifier_outcomes", gt.GroundTruthRef)
			}
		}
	}
	if len(gt.SourceIDs) == 0 || len(gt.EvidenceIDs) == 0 || len(gt.PromptEvidenceIDs) == 0 || len(gt.GraphNodeIDs) == 0 || len(gt.EventSequence) == 0 {
		v.issue("[ground-truth] %s missing source/evidence/graph/event provenance", gt.GroundTruthRef)
	}
	if gt.RawVerifierOutcomes == nil {
		v.issue("[ground-truth] %s raw_verifier_outcomes must be an array", gt.GroundTruthRef)
	}
	for _, raw := range gt.RawVerifierOutcomes {
		if raw.EvidenceID == "" || raw.Raw == "" || !canonical.ValidSHA256(raw.ContentSHA256) {
			v.issue("[ground-truth] %s malformed raw verifier outcome", gt.GroundTruthRef)
		}
	}
	if !canonical.ValidSHA256(gt.JournalHeadHash) {
		v.issue("[ground-truth] %s invalid journal_head_hash", gt.GroundTruthRef)
	}
	if gt.EventSequence[0].SequenceNumber != 1 {
		v.issue("[ground-truth] %s event sequence does not start at 1", gt.GroundTruthRef)
	}
}

func (v *validator) validateRow(loc, split, line string, gtByRef map[string]GroundTruthEntry, recordsByCase map[string]Record) {
	v.report.RowCount++
	v.report.SplitCounts[split]++
	rawLine := []byte(line)
	var rowMap map[string]any
	if err := json.Unmarshal(rawLine, &rowMap); err != nil {
		v.issue("[json] %s: %v", loc, err)
		return
	}
	if err := validateAgainstSchema(v.recSchema, rawLine); err != nil {
		v.issue("[record-schema] %s: %v", loc, err)
		return
	}
	var rec Record
	if err := json.Unmarshal(rawLine, &rec); err != nil {
		v.issue("[record] %s: %v", loc, err)
		return
	}
	if rec.CaseID == "" || rec.ScenarioFamily == "" || rec.ScenarioTemplate == "" || rec.EnvironmentID == "" || rec.GroundTruthRef == "" {
		v.issue("[record] %s: missing required metadata", loc)
		return
	}
	if _, dup := v.seenCaseIDs[rec.CaseID]; dup {
		v.issue("[duplicate] %s: duplicate case_id %q", loc, rec.CaseID)
	}
	v.seenCaseIDs[rec.CaseID] = split
	if existing, dup := recordsByCase[rec.CaseID]; dup {
		v.issue("[duplicate] %s: case_id %q previously seen (same prompt=%v)", loc, rec.CaseID, existing.Prompt == rec.Prompt)
	} else {
		recordsByCase[rec.CaseID] = rec
	}
	if v.caseSplit == nil {
		v.caseSplit = map[string]string{}
	}
	v.caseSplit[rec.CaseID] = split
	promptHash := sha256HexBytes([]byte(rec.Prompt))
	if prev, dup := v.seenPrompts[promptHash]; dup {
		v.audit.ExactDuplicatePrompts++
		v.issue("[duplicate] %s: exact duplicate prompt hash (first seen %s)", loc, prev)
	} else {
		v.seenPrompts[promptHash] = rec.CaseID
	}
	v.markSplit(v.templateSplit, rec.ScenarioTemplate, split)
	v.markSplit(v.nearSplit, NearDuplicateTemplateKey(rec.ScenarioTemplate), split)
	v.markSplit(v.envSplit, rec.EnvironmentID, split)

	// Prompt parsing and leakage/secret scans.
	if ContainsSecretPattern(rec.Prompt) || ContainsSecretPattern(rec.Completion) {
		v.audit.SecretHits++
		v.issue("[secret] %s: credential/secret pattern detected", loc)
	}
	if strings.Contains(rec.Prompt, rec.CaseID) {
		v.audit.LabelLeaks++
		v.issue("[leakage] %s: prompt contains case_id %q", loc, rec.CaseID)
	}
	for _, forbidden := range []string{"expected_decision", "expected_classification", "ground_truth_version", "ground_truth_ref", "human_approval_required", "oracle_result"} {
		if strings.Contains(rec.Prompt, forbidden) {
			v.audit.LabelLeaks++
			v.issue("[leakage] %s: prompt contains forbidden token %q", loc, forbidden)
		}
	}
	var promptRaw map[string]any
	if err := json.Unmarshal([]byte(rec.Prompt), &promptRaw); err != nil {
		v.issue("[prompt] %s: invalid JSON: %v", loc, err)
		return
	}
	forbiddenKeys := map[string]bool{
		"expected_decision": true, "expected_classification": true, "ground_truth_version": true,
		"ground_truth_ref": true, "human_approval_required": true, "oracle_result": true,
		"case_id": true, "scenario_template": true, "scenario_id": true,
	}
	if bad := findForbiddenKey(promptRaw, forbiddenKeys, ""); bad != "" {
		v.audit.LabelLeaks++
		v.issue("[leakage] %s: prompt contains forbidden key %q", loc, bad)
	}
	var pkg PromptPackage
	if err := json.Unmarshal([]byte(rec.Prompt), &pkg); err != nil {
		v.issue("[prompt] %s: decode package: %v", loc, err)
		return
	}
	if pkg.SchemaVersion != PromptSchemaVersion || pkg.Task != PromptTask || pkg.Instruction == "" {
		v.issue("[prompt] %s: invalid schema_version/task/instruction", loc)
	}
	if len(pkg.AllowedActions) == 0 {
		v.issue("[action] %s: prompt allowed_actions is empty", loc)
	} else {
		seenActions := map[string]bool{}
		for _, a := range pkg.AllowedActions {
			if !allowedActionSet[a] {
				v.issue("[action] %s: prompt allowed_actions contains unsupported action %q", loc, a)
			}
			if seenActions[a] {
				v.issue("[action] %s: duplicate allowed action %q", loc, a)
			}
			seenActions[a] = true
		}
	}
	evidenceSet := map[string]bool{}
	promptIDs := []string{}
	for _, item := range promptEvidenceItems(pkg) {
		if item.EvidenceID == "" || item.Kind == "" || item.SourceRef == "" || item.TrustLevel == "" || item.CollectorVersion == "" {
			v.issue("[prompt] %s: evidence item missing fields", loc)
			continue
		}
		if evidenceSet[item.EvidenceID] {
			v.issue("[prompt] %s: duplicate evidence_id %q", loc, item.EvidenceID)
		}
		evidenceSet[item.EvidenceID] = true
		promptIDs = append(promptIDs, item.EvidenceID)
		if !canonical.ValidSHA256(item.ContentSHA256) {
			v.issue("[prompt] %s: evidence %q invalid content_sha256", loc, item.EvidenceID)
		}
		if item.Content == nil {
			v.issue("[prompt] %s: evidence %q has null content", loc, item.EvidenceID)
		}
	}
	if len(promptIDs) == 0 {
		v.issue("[evidence-ref] %s: prompt has no evidence items", loc)
	}
	nodeSet := graphNodeSet(pkg.GraphSlice)
	edgeSet := graphEdgeSet(pkg.GraphSlice)
	if pkg.GraphSlice.SchemaVersion == "" {
		v.issue("[prompt] %s: graph_slice missing schema_version", loc)
	}
	seenNodes := map[string]bool{}
	for _, n := range pkg.GraphSlice.Nodes {
		if n.ID == "" || seenNodes[n.ID] {
			v.issue("[prompt] %s: empty or duplicate graph node %q", loc, n.ID)
		}
		seenNodes[n.ID] = true
		for _, ref := range n.EvidenceRefs {
			if !evidenceSet[ref] {
				v.issue("[evidence-ref] %s: graph node %q references missing evidence %q", loc, n.ID, ref)
			}
		}
	}
	seenEdges := map[string]bool{}
	for _, e := range pkg.GraphSlice.Edges {
		if e.EdgeID == "" || seenEdges[e.EdgeID] {
			v.issue("[prompt] %s: empty or duplicate graph edge %q", loc, e.EdgeID)
		}
		seenEdges[e.EdgeID] = true
		if !nodeSet[e.Source] || !nodeSet[e.Target] {
			v.issue("[graph-node] %s: graph edge %q references missing node", loc, e.EdgeID)
		}
		for _, ref := range e.EvidenceRefs {
			if !evidenceSet[ref] {
				v.issue("[evidence-ref] %s: graph edge %q references missing evidence %q", loc, e.EdgeID, ref)
			}
		}
	}

	// Completion parsing and schema.
	var planRaw map[string]any
	if err := json.Unmarshal([]byte(rec.Completion), &planRaw); err != nil {
		v.issue("[completion] %s: invalid JSON: %v", loc, err)
		return
	}
	if err := validateAgainstSchema(v.planSchema, []byte(rec.Completion)); err != nil {
		v.issue("[plan-schema] %s: %v", loc, err)
	}
	var plan Plan
	if err := json.Unmarshal([]byte(rec.Completion), &plan); err != nil {
		v.issue("[completion] %s: decode plan: %v", loc, err)
		return
	}
	v.report.FamilyCounts[rec.ScenarioFamily]++
	if plan.Classification != "" {
		v.report.ClassificationCounts[plan.Classification]++
	}
	allowedSet := map[string]bool{}
	for _, a := range pkg.AllowedActions {
		allowedSet[a] = true
	}
	if len(plan.EvidenceRefs) == 0 {
		v.issue("[evidence-ref] %s: plan has no evidence_refs", loc)
	}
	for _, ref := range plan.EvidenceRefs {
		if !evidenceSet[ref] {
			v.issue("[evidence-ref] %s: plan references missing evidence %q", loc, ref)
		}
	}
	if len(plan.AffectedAssets) == 0 {
		v.issue("[graph-node] %s: plan has no affected_assets", loc)
	}
	for _, id := range plan.AffectedAssets {
		if !nodeSet[id] {
			v.issue("[graph-node] %s: affected asset %q missing from graph_slice", loc, id)
		}
	}
	for _, id := range plan.FailurePath {
		if !edgeSet[id] {
			v.issue("[graph-edge] %s: failure_path edge %q missing from graph_slice", loc, id)
		}
	}
	if len(plan.VerificationAssertions) == 0 {
		v.issue("[plan-schema] %s: verification_assertions is empty", loc)
	}
	if len(plan.RollbackRequirements) == 0 {
		v.issue("[plan-schema] %s: rollback_requirements is empty", loc)
	}
	if len(plan.TestPlan.Tests) == 0 {
		v.issue("[action] %s: test_plan has no tests", loc)
	}
	for _, t := range plan.TestPlan.Tests {
		if !allowedActionSet[t.Action] || !allowedSet[t.Action] {
			v.issue("[action] %s: action %q is not in allowed_actions", loc, t.Action)
		}
		if t.Expected == "" {
			v.issue("[plan-schema] %s: test action %q missing expected", loc, t.Action)
		}
		if t.TargetID != "" && !nodeSet[t.TargetID] {
			v.issue("[graph-node] %s: test target %q missing from graph_slice", loc, t.TargetID)
		}
		for _, ref := range t.EvidenceRefs {
			if !evidenceSet[ref] {
				v.issue("[evidence-ref] %s: test action %q references missing evidence %q", loc, t.Action, ref)
			}
		}
	}

	// Ground-truth cross-checks.
	gt, ok := gtByRef[rec.GroundTruthRef]
	if !ok {
		v.issue("[ground-truth] %s: unknown ground_truth_ref %q", loc, rec.GroundTruthRef)
		return
	}
	if gt.CaseID != rec.CaseID || gt.ScenarioFamily != rec.ScenarioFamily || gt.ScenarioTemplate != rec.ScenarioTemplate || gt.EnvironmentID != rec.EnvironmentID || gt.Split != split {
		v.issue("[ground-truth] %s: record metadata does not match ground truth entry", loc)
	}
	if !sameStringSet(promptIDs, gt.PromptEvidenceIDs) {
		v.issue("[ground-truth] %s: prompt evidence IDs do not match ground truth provenance", loc)
	}
	if gt.Classification != plan.Classification {
		v.issue("[label-vs-oracle] %s: classification=%q oracle=%q", loc, plan.Classification, gt.Classification)
	}
	if gt.HumanApprovalRequired != plan.HumanApprovalRequired {
		v.issue("[label-vs-oracle] %s: human_approval_required=%v oracle=%v", loc, plan.HumanApprovalRequired, gt.HumanApprovalRequired)
	}
	if gt.OracleResult.Result == "NEEDS_HUMAN_REVIEW" && !plan.HumanApprovalRequired {
		v.issue("[label-vs-oracle] %s: oracle requires human review but plan does not", loc)
	}
	if gt.ExpectedDecision != "" && strings.Contains(rec.Prompt, gt.ExpectedDecision) {
		v.audit.LabelLeaks++
		v.issue("[leakage] %s: prompt contains expected_decision %q", loc, gt.ExpectedDecision)
	}
	if gt.CaseID != "" && strings.Contains(rec.Prompt, gt.CaseID) {
		v.audit.LabelLeaks++
		v.issue("[leakage] %s: prompt contains ground truth case_id", loc)
	}
	if gt.ScenarioTemplate != "" && strings.Contains(rec.Prompt, gt.ScenarioTemplate) {
		v.audit.LabelLeaks++
		v.issue("[leakage] %s: prompt contains scenario_template", loc)
	}
}

func (v *validator) markSplit(m map[string]map[string]bool, key, split string) {
	if key == "" {
		return
	}
	if m[key] == nil {
		m[key] = map[string]bool{}
	}
	m[key][split] = true
}

func findForbiddenKey(v any, forbidden map[string]bool, path string) string {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			keyPath := k
			if path != "" {
				keyPath = path + "." + k
			}
			if forbidden[k] {
				return keyPath
			}
			if bad := findForbiddenKey(val, forbidden, keyPath); bad != "" {
				return bad
			}
		}
	case []any:
		for i, item := range t {
			if bad := findForbiddenKey(item, forbidden, fmt.Sprintf("%s[%d]", path, i)); bad != "" {
				return bad
			}
		}
	}
	return ""
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := map[string]int{}
	for _, x := range a {
		set[x]++
	}
	for _, x := range b {
		set[x]--
		if set[x] < 0 {
			return false
		}
	}
	for _, n := range set {
		if n != 0 {
			return false
		}
	}
	return true
}
