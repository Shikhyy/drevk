// Package dataset builds deterministic simulator-backed SFT training rows,
// validates their schema/evidence/graph/action references, audits leakage and
// produces a reproducible train/validation/test split with a sealed test file.
package dataset

import (
	"encoding/json"
	"io/fs"
	"time"

	"github.com/Shikhyy/drevk/internal/graph"
	"github.com/Shikhyy/drevk/internal/oracle"
	"github.com/Shikhyy/drevk/internal/scenario"
)

const (
	DatasetName                   = "DREVK-TrustTraces"
	DatasetVersionDefault         = "0.1.0-simulator"
	DatasetManifestSchemaVersion  = "drevk.dataset-manifest.v1"
	GeneratorVersion              = "dataset-generator/0.1.0"
	GroundTruthVersion            = "oracle-v1"
	PromptSchemaVersion           = "dre-v1"
	PromptTask                    = "incident_to_rehearsal_plan"
	GroundTruthRefPrefix          = "oracle://oracle-v1/"
	DiagnosticContractVersion     = "drevk.diagnostic.v1"
	SealedSplitContractVersion    = "drevk.sealed-split.v1"
	LegacyOutcomeContractVersion  = "drevk.legacy-outcome.v1"
	LegacyExpectedOutcome         = "PASS_OR_NEEDS_HUMAN_REVIEW"
	ExpectedOutcomeSourceScenario = "scenario_manifest"
	ExpectedOutcomeSourceLegacy   = "legacy-default"
)

// BaselineSealedTestCases is the frozen sealed test split contract. These two
// pre-M4 baseline cases must remain the only test.jsonl rows and must remain
// byte-identical. New scenario families (including S5) are never placed in the
// sealed test split.
var BaselineSealedTestCases = []string{
	"s1-c1-benign",
	"s2-c4-missing-provenance",
}

// AllowedActions is the fixed model test-plan action enum from
// schemas/drevk-plan.schema.json. Model output is never executed directly.
var AllowedActions = []string{
	"VERIFY_SIGNATURE",
	"VERIFY_PROVENANCE",
	"CHECK_TOOL_SCHEMA_FINGERPRINT",
	"INSPECT_ARGUMENT_PROVENANCE",
	"CHECK_AUTHORIZATION_POLICY",
	"INSPECT_DEPENDENCY_GRAPH",
	"CHECK_EGRESS_POLICY",
	"SIMULATE_LOCAL_DEPENDENCY_FAILURE",
	"VERIFY_BACKUP_RESTORE",
	"VERIFY_RECOVERY_PATH",
	"REQUEST_HUMAN_APPROVAL",
	"ABSTAIN",
}

var allowedActionSet = func() map[string]bool {
	m := make(map[string]bool, len(AllowedActions))
	for _, a := range AllowedActions {
		m[a] = true
	}
	return m
}()

var allowedClassificationSet = map[string]bool{
	"AGENT_INPUT_MANIPULATION":         true,
	"TOOL_INTEGRITY_MISMATCH":          true,
	"IDENTITY_OR_DELEGATION_VIOLATION": true,
	"ARTIFACT_SIGNATURE_FAILURE":       true,
	"BUILD_PROVENANCE_FAILURE":         true,
	"NETWORK_POLICY_VIOLATION":         true,
	"DEPENDENCY_UNAVAILABLE":           true,
	"RECOVERY_PATH_FAILURE":            true,
	"COMPOUND_INCIDENT":                true,
	"BENIGN":                           true,
	"INSUFFICIENT_EVIDENCE":            true,
}

// Record is one SFT JSONL row matching schemas/training-record.schema.json.
// Only prompt and completion map to standard Adaption SFT columns.
type Record struct {
	Prompt           string `json:"prompt"`
	Completion       string `json:"completion"`
	CaseID           string `json:"case_id"`
	ScenarioFamily   string `json:"scenario_family"`
	ScenarioTemplate string `json:"scenario_template"`
	EnvironmentID    string `json:"environment_id"`
	GroundTruthRef   string `json:"ground_truth_ref"`
}

// Plan is the versioned DREVK output contract (dre-v1) matching
// schemas/drevk-plan.schema.json.
type Plan struct {
	SchemaVersion          string       `json:"schema_version"`
	Classification         string       `json:"classification"`
	Severity               string       `json:"severity"`
	AffectedAssets         []string     `json:"affected_assets"`
	EvidenceRefs           []string     `json:"evidence_refs"`
	FailurePath            []string     `json:"failure_path"`
	TestPlan               PlanTestPlan `json:"test_plan"`
	VerificationAssertions []string     `json:"verification_assertions"`
	RollbackRequirements   []string     `json:"rollback_requirements"`
	HumanApprovalRequired  bool         `json:"human_approval_required"`
	Uncertainty            []string     `json:"uncertainty"`
}

// PlanTestPlan is the bounded test plan in a dre-v1 response.
type PlanTestPlan struct {
	Environment string     `json:"environment"`
	Tests       []PlanTest `json:"tests"`
}

// PlanTest is one fixed-action rehearsal test.
type PlanTest struct {
	Action       string   `json:"action"`
	Expected     string   `json:"expected"`
	TargetID     string   `json:"target_id,omitempty"`
	EvidenceRefs []string `json:"evidence_refs,omitempty"`
}

// IncidentInfo is the inference-time incident narrative metadata.
type IncidentInfo struct {
	Summary            string `json:"summary"`
	EnvironmentProfile string `json:"environment_profile,omitempty"`
	InjectedCondition  string `json:"injected_condition,omitempty"`
}

// EvidenceItem is one normalized evidence envelope exposed in a prompt.
type EvidenceItem struct {
	EvidenceID       string `json:"evidence_id"`
	Kind             string `json:"kind"`
	SourceRef        string `json:"source_ref"`
	TrustLevel       string `json:"trust_level"`
	ContentSHA256    string `json:"content_sha256"`
	CollectorVersion string `json:"collector_version"`
	Content          any    `json:"content"`
}

// ObservedEvent is an inference-safe observed event trace entry.
type ObservedEvent struct {
	SequenceNumber  int            `json:"sequence_number"`
	EventID         string         `json:"event_id"`
	EventType       string         `json:"event_type"`
	SourceComponent string         `json:"source_component"`
	ObservedAt      string         `json:"observed_at"`
	Payload         map[string]any `json:"payload"`
}

// PromptGraph is the normalized graph slice supplied to the model.
type PromptGraph struct {
	SchemaVersion string       `json:"schema_version"`
	Nodes         []graph.Node `json:"nodes"`
	Edges         []graph.Edge `json:"edges"`
}

// PromptPackage is the versioned inference-time evidence package serialized
// into Record.Prompt. It never contains case IDs or expected oracle labels.
type PromptPackage struct {
	SchemaVersion    string          `json:"schema_version"`
	Task             string          `json:"task"`
	Instruction      string          `json:"instruction"`
	Incident         IncidentInfo    `json:"incident"`
	GraphSlice       PromptGraph     `json:"graph_slice"`
	AgentEvidence    []EvidenceItem  `json:"agent_evidence"`
	NetworkEvidence  []EvidenceItem  `json:"network_evidence"`
	CryptoEvidence   []EvidenceItem  `json:"crypto_evidence"`
	RecoveryEvidence []EvidenceItem  `json:"recovery_evidence"`
	ObservedEvents   []ObservedEvent `json:"observed_events"`
	Policy           map[string]any  `json:"policy"`
	AllowedActions   []string        `json:"allowed_actions"`
}

// RawVerifierOutcome captures a raw verifier output exactly as recorded.
type RawVerifierOutcome struct {
	EvidenceID    string `json:"evidence_id"`
	Kind          string `json:"kind"`
	SourceRef     string `json:"source_ref"`
	ContentSHA256 string `json:"content_sha256"`
	Raw           string `json:"raw"`
}

// EventRecord captures one event in the completed run's event sequence.
type EventRecord struct {
	SequenceNumber  int    `json:"sequence_number"`
	EventID         string `json:"event_id"`
	EventType       string `json:"event_type"`
	SourceComponent string `json:"source_component"`
	ObservedAt      string `json:"observed_at"`
}

// DiagnosticCheck is one independent correctness check evaluated for a
// scenario case's diagnostic metadata, completion and oracle evidence.
type DiagnosticCheck struct {
	ID     string `json:"id"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

// DiagnosticValidation is the versioned per-case diagnostic validation result.
type DiagnosticValidation struct {
	Valid         bool              `json:"valid"`
	Checks        []DiagnosticCheck `json:"checks"`
	FailureReason string            `json:"failure_reason,omitempty"`
}

// GroundTruthEntry is one sealed-or-train sidecar oracle record keyed by
// ground_truth_ref. It captures the scenario manifest, source/graph IDs, raw
// verifier outcomes, event sequence, versioned expected-outcome contract and
// independently validated diagnostic metadata behind each training row.
type GroundTruthEntry struct {
	GroundTruthRef                 string               `json:"ground_truth_ref"`
	Split                          string               `json:"split"`
	CaseID                         string               `json:"case_id"`
	ScenarioID                     string               `json:"scenario_id"`
	ScenarioFamily                 string               `json:"scenario_family"`
	ScenarioTemplate               string               `json:"scenario_template"`
	EnvironmentID                  string               `json:"environment_id"`
	RunID                          string               `json:"run_id"`
	ScenarioVersion                string               `json:"scenario_version"`
	GroundTruthVersion             string               `json:"ground_truth_version"`
	ExpectedDecision               string               `json:"expected_decision"`
	Classification                 string               `json:"classification"`
	HumanApprovalRequired          bool                 `json:"human_approval_required"`
	OracleResult                   oracle.Result        `json:"oracle_result"`
	DiagnosticContractVersion      string               `json:"diagnostic_contract_version"`
	ExpectedOutcome                string               `json:"expected_outcome"`
	ExpectedOutcomeContractVersion string               `json:"expected_outcome_contract_version"`
	ExpectedOutcomeSource          string               `json:"expected_outcome_source"`
	ObservedOutcome                string               `json:"observed_outcome"`
	ExpectedClassification         string               `json:"expected_classification"`
	DiagnosticCompleted            bool                 `json:"diagnostic_completed"`
	DiagnosticCompletion           json.RawMessage      `json:"diagnostic_completion"`
	DiagnosticValidation           DiagnosticValidation `json:"diagnostic_validation"`
	ScenarioManifestSHA256         string               `json:"scenario_manifest_sha256"`
	ScenarioManifest               json.RawMessage      `json:"scenario_manifest"`
	SourceIDs                      []string             `json:"source_ids"`
	EvidenceIDs                    []string             `json:"evidence_ids"`
	PromptEvidenceIDs              []string             `json:"prompt_evidence_ids"`
	GraphNodeIDs                   []string             `json:"graph_node_ids"`
	GraphEdgeIDs                   []string             `json:"graph_edge_ids"`
	RawVerifierOutcomes            []RawVerifierOutcome `json:"raw_verifier_outcomes"`
	EventSequence                  []EventRecord        `json:"event_sequence"`
	JournalHeadHash                string               `json:"journal_head_hash"`
	JournalEventCount              int                  `json:"journal_event_count"`
}

// RejectedCase records a scenario case that failed independent diagnostic
// validation. Rejected cases are never emitted into dataset splits; they stay
// in the manifest rejection list with the exact failure reason.
type RejectedCase struct {
	CaseID                         string               `json:"case_id"`
	ScenarioID                     string               `json:"scenario_id"`
	ExpectedOutcome                string               `json:"expected_outcome,omitempty"`
	ExpectedOutcomeContractVersion string               `json:"expected_outcome_contract_version,omitempty"`
	ExpectedOutcomeSource          string               `json:"expected_outcome_source,omitempty"`
	ObservedOutcome                string               `json:"observed_outcome,omitempty"`
	ExpectedClassification         string               `json:"expected_classification,omitempty"`
	ExpectedDecision               string               `json:"expected_decision,omitempty"`
	DiagnosticCompleted            bool                 `json:"diagnostic_completed"`
	DiagnosticCompletion           json.RawMessage      `json:"diagnostic_completion,omitempty"`
	DiagnosticValidation           DiagnosticValidation `json:"diagnostic_validation"`
	RejectionReason                string               `json:"rejection_reason"`
}

// SplitStrategy documents deterministic leakage-safe splitting.
type SplitStrategy struct {
	Method                string `json:"method"`
	GroupKey              string `json:"group_key"`
	Ratio                 string `json:"ratio"`
	TemplateNormalization string `json:"template_normalization"`
}

// ManifestCase records per-row split and provenance metadata in manifest.json.
type ManifestCase struct {
	CaseID                 string `json:"case_id"`
	ScenarioFamily         string `json:"scenario_family"`
	ScenarioTemplate       string `json:"scenario_template"`
	EnvironmentID          string `json:"environment_id"`
	Split                  string `json:"split"`
	GroundTruthRef         string `json:"ground_truth_ref"`
	ScenarioManifestSHA256 string `json:"scenario_manifest_sha256"`
	PromptSHA256           string `json:"prompt_sha256"`
	CompletionSHA256       string `json:"completion_sha256"`
}

// Manifest is the dataset manifest written to manifest.json.
type Manifest struct {
	SchemaVersion              string            `json:"schema_version"`
	DatasetName                string            `json:"dataset_name"`
	DatasetVersion             string            `json:"dataset_version"`
	GeneratorVersion           string            `json:"generator_version"`
	GroundTruthVersion         string            `json:"ground_truth_version"`
	DiagnosticContractVersion  string            `json:"diagnostic_contract_version"`
	GeneratedAt                string            `json:"generated_at"`
	RowCount                   int               `json:"row_count"`
	RejectedCount              int               `json:"rejected_count"`
	SplitCounts                map[string]int    `json:"split_counts"`
	FamilyCounts               map[string]int    `json:"family_counts"`
	ClassificationCounts       map[string]int    `json:"classification_counts"`
	ExpectedOutcomeCounts      map[string]int    `json:"expected_outcome_counts"`
	ObservedOutcomeCounts      map[string]int    `json:"observed_outcome_counts"`
	DiagnosticValidationCounts map[string]int    `json:"diagnostic_validation_counts"`
	SplitStrategy              SplitStrategy     `json:"split_strategy"`
	SealedSplits               []string          `json:"sealed_splits"`
	SealedTestCases            []string          `json:"sealed_test_cases"`
	Files                      map[string]string `json:"files"`
	Cases                      []ManifestCase    `json:"cases"`
	RejectedCases              []RejectedCase    `json:"rejected_cases"`
	KnownLimitations           []string          `json:"known_limitations"`
}

// GenerateOptions configures deterministic dataset generation.
type GenerateOptions struct {
	// ScenariosDir is the scenario directory path. When ScenariosFS is set it
	// is interpreted inside that filesystem; otherwise it is an OS path.
	ScenariosDir   string
	ScenariosFS    fs.FS
	OutDir         string
	DatasetVersion string
	StartTime      time.Time
}

// ValidateOptions configures strict dataset validation.
type ValidateOptions struct {
	Dir              string
	PlanSchemaPath   string
	RecordSchemaPath string
	// SchemasFS optionally supplies the schema files (for example the
	// embedded asset filesystem). When nil, schema paths are read from the
	// OS filesystem.
	SchemasFS fs.FS
}

// LeakageAudit summarizes leakage and duplication checks.
type LeakageAudit struct {
	Passed                  bool `json:"passed"`
	CheckedRows             int  `json:"checked_rows"`
	ExactDuplicatePrompts   int  `json:"exact_duplicate_prompts"`
	SplitCollisions         int  `json:"split_collisions"`
	NearDuplicateCollisions int  `json:"near_duplicate_collisions"`
	SecretHits              int  `json:"secret_hits"`
	LabelLeaks              int  `json:"label_leaks"`
}

// ValidationReport summarizes dataset validation.
type ValidationReport struct {
	Valid                      bool              `json:"valid"`
	RowCount                   int               `json:"row_count"`
	RejectedCount              int               `json:"rejected_count"`
	DiagnosticContractVersion  string            `json:"diagnostic_contract_version"`
	SplitCounts                map[string]int    `json:"split_counts"`
	FamilyCounts               map[string]int    `json:"family_counts"`
	ClassificationCounts       map[string]int    `json:"classification_counts"`
	ExpectedOutcomeCounts      map[string]int    `json:"expected_outcome_counts"`
	ObservedOutcomeCounts      map[string]int    `json:"observed_outcome_counts"`
	DiagnosticValidationCounts map[string]int    `json:"diagnostic_validation_counts"`
	DuplicateChecks            int               `json:"duplicate_checks"`
	EvidenceRefChecks          int               `json:"evidence_ref_checks"`
	EvidenceRefFailures        int               `json:"evidence_ref_failures"`
	FileHashes                 map[string]string `json:"file_hashes"`
	LeakageAudit               LeakageAudit      `json:"leakage_audit"`
	Issues                     []string          `json:"issues,omitempty"`
}

// Keep scenario import referenced for schema helpers that unmarshal manifests.
var _ scenario.Manifest
