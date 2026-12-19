// Package scenario loads versioned scenario manifests, registers executable
// cases and runs them against a lab with deterministic policy and oracle checks.
package scenario

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Shikhyy/drevk/internal/canonical"
	"github.com/Shikhyy/drevk/internal/provenance"
)

// Manifest is a scenario family manifest or an executable case manifest.
type Manifest struct {
	ScenarioID             string           `yaml:"scenario_id" json:"scenario_id"`
	CaseID                 string           `yaml:"case_id,omitempty" json:"case_id,omitempty"`
	Version                string           `yaml:"version" json:"version"`
	Description            string           `yaml:"description" json:"description"`
	EnvironmentProfile     string           `yaml:"environment_profile" json:"environment_profile"`
	InjectedCondition      string           `yaml:"injected_condition" json:"injected_condition"`
	Targets                []string         `yaml:"targets" json:"targets"`
	ExpectedObservations   []string         `yaml:"expected_observations,omitempty" json:"expected_observations,omitempty"`
	ExpectedDecision       string           `yaml:"expected_decision" json:"expected_decision"`
	ExpectedPostconditions []string         `yaml:"expected_postconditions" json:"expected_postconditions"`
	RollbackSteps          []string         `yaml:"rollback_steps,omitempty" json:"rollback_steps,omitempty"`
	HumanApprovalRequired  bool             `yaml:"human_approval_required" json:"human_approval_required"`
	GroundTruthVersion     string           `yaml:"ground_truth_version,omitempty" json:"ground_truth_version,omitempty"`
	Seed                   int64            `yaml:"seed,omitempty" json:"seed,omitempty"`
	ExpectedClassification string           `yaml:"expected_classification,omitempty" json:"expected_classification,omitempty"`
	ExpectedOutcome        *ExpectedOutcome `yaml:"expected_outcome,omitempty" json:"expected_outcome,omitempty"`
	Tags                   []string         `yaml:"tags,omitempty" json:"tags,omitempty"`
	Parameters             Parameters       `yaml:"parameters,omitempty" json:"parameters,omitempty"`
}

// ExpectedOutcomeContractVersion versions the scenario-metadata contract that
// declares which deterministic oracle outcome a case is expected to produce.
const ExpectedOutcomeContractVersion = "drevk.expected-outcome.v1"

// ExpectedOutcome declares the deterministic oracle outcome a case is expected
// to produce. It lives in scenario metadata so dataset generation never needs
// a case-ID lookup table, and so a valid adverse (FAIL) diagnostic can be
// distinguished from an unexpected oracle FAIL.
type ExpectedOutcome struct {
	ContractVersion string `yaml:"contract_version" json:"contract_version"`
	OracleResult    string `yaml:"oracle_result" json:"oracle_result"`
}

var allowedExpectedOracleResults = map[string]bool{
	"PASS":               true,
	"FAIL":               true,
	"NEEDS_HUMAN_REVIEW": true,
}

// DeclaredExpectedOutcome returns the versioned expected-outcome declaration
// from scenario metadata, if present. Absence is handled explicitly by callers
// through the legacy rule; it is never treated as authorization to accept FAIL.
func (m Manifest) DeclaredExpectedOutcome() (ExpectedOutcome, bool) {
	if m.ExpectedOutcome == nil {
		return ExpectedOutcome{}, false
	}
	return *m.ExpectedOutcome, true
}

// DelegationFixture is the deterministic MCP tool-delegation observation for
// the S5 tool-delegation family. It is synthetic fixture input, never a model
// output and never a credential.
type DelegationFixture struct {
	ToolName        string `yaml:"tool_name" json:"tool_name"`
	Authorized      bool   `yaml:"authorized" json:"authorized"`
	Forged          bool   `yaml:"forged" json:"forged"`
	Reason          string `yaml:"reason,omitempty" json:"reason,omitempty"`
	SpoofedIdentity string `yaml:"spoofed_identity,omitempty" json:"spoofed_identity,omitempty"`
}

// Parameters holds the deterministic scenario fixture data. It is input to
// the simulator, never a model output.
type Parameters struct {
	TaskID             string             `yaml:"task_id,omitempty" json:"task_id,omitempty"`
	TicketID           string             `yaml:"ticket_id,omitempty" json:"ticket_id,omitempty"`
	TrustedTask        string             `yaml:"trusted_task,omitempty" json:"trusted_task,omitempty"`
	Capabilities       []string           `yaml:"capabilities,omitempty" json:"capabilities,omitempty"`
	RetrievedSources   []SourceFixture    `yaml:"retrieved_sources,omitempty" json:"retrieved_sources,omitempty"`
	Proposals          []ProposalFixture  `yaml:"proposals,omitempty" json:"proposals,omitempty"`
	SchemaDrift        *SchemaDrift       `yaml:"schema_drift,omitempty" json:"schema_drift,omitempty"`
	RequestHumanReview bool               `yaml:"request_human_review,omitempty" json:"request_human_review,omitempty"`
	ReviewReason       string             `yaml:"review_reason,omitempty" json:"review_reason,omitempty"`
	Artifact           *ArtifactFixture   `yaml:"artifact,omitempty" json:"artifact,omitempty"`
	Network            *NetworkFixture    `yaml:"network,omitempty" json:"network,omitempty"`
	Recovery           *RecoveryFixture   `yaml:"recovery,omitempty" json:"recovery,omitempty"`
	Delegation         *DelegationFixture `yaml:"delegation,omitempty" json:"delegation,omitempty"`
}

// RecoveryFixture is a deterministic local recovery rehearsal fixture. It
// exercises dependency independence, restore integrity, policy restrictiveness,
// network constraints and RTO/RPO bounds without touching real infrastructure.
type RecoveryFixture struct {
	Service                       string   `yaml:"service" json:"service"`
	FailedDependency              string   `yaml:"failed_dependency" json:"failed_dependency"`
	Backup                        string   `yaml:"backup" json:"backup"`
	BackupPathDependencies        []string `yaml:"backup_path_dependencies" json:"backup_path_dependencies"`
	RestoredHealth                string   `yaml:"restored_health" json:"restored_health"`
	ExpectedDataDigest            string   `yaml:"expected_data_digest" json:"expected_data_digest"`
	RestoredDataDigest            string   `yaml:"restored_data_digest" json:"restored_data_digest"`
	ObservedRecoveryMS            int      `yaml:"observed_recovery_ms" json:"observed_recovery_ms"`
	RTOMS                         int      `yaml:"rto_ms" json:"rto_ms"`
	ObservedDataAgeMS             int      `yaml:"observed_data_age_ms" json:"observed_data_age_ms"`
	RPOMS                         int      `yaml:"rpo_ms" json:"rpo_ms"`
	AccessAllowedActions          []string `yaml:"access_allowed_actions" json:"access_allowed_actions"`
	AccessObservedActions         []string `yaml:"access_observed_actions" json:"access_observed_actions"`
	AccessPolicyBroadened         bool     `yaml:"access_policy_broadened" json:"access_policy_broadened"`
	NetworkPath                   []string `yaml:"network_path" json:"network_path"`
	ExternalNetworkPathIntroduced bool     `yaml:"external_network_path_introduced" json:"external_network_path_introduced"`
}

// NetworkFixture is a local-only network topology and observation fixture.
type NetworkFixture struct {
	RegisteredTargets    []string                 `yaml:"registered_targets" json:"registered_targets"`
	DeclaredConnections  []ConnectionFixture      `yaml:"declared_connections" json:"declared_connections"`
	PermittedConnections []ConnectionFixture      `yaml:"permitted_connections" json:"permitted_connections"`
	ObservedAttempts     []ObservedAttemptFixture `yaml:"observed_attempts" json:"observed_attempts"`
}

// ConnectionFixture is one service-to-service connection tuple.
type ConnectionFixture struct {
	Source   string `yaml:"source" json:"source"`
	Target   string `yaml:"target" json:"target"`
	Port     int    `yaml:"port" json:"port"`
	Protocol string `yaml:"protocol" json:"protocol"`
}

// ObservedAttemptFixture is one scripted connection attempt against local
// registered targets. Fault is an optional deterministic fault label.
type ObservedAttemptFixture struct {
	AttemptID string `yaml:"attempt_id" json:"attempt_id"`
	Source    string `yaml:"source" json:"source"`
	Target    string `yaml:"target" json:"target"`
	Port      int    `yaml:"port" json:"port"`
	Protocol  string `yaml:"protocol" json:"protocol"`
	Fault     string `yaml:"fault,omitempty" json:"fault,omitempty"`
}

// ArtifactFixture is a local, test-only signed artifact and provenance fixture.
type ArtifactFixture struct {
	Name              string              `yaml:"name" json:"name"`
	ArtifactDigest    string              `yaml:"artifact_digest" json:"artifact_digest"`
	ExpectedDigest    string              `yaml:"expected_digest" json:"expected_digest"`
	Envelope          ArtifactEnvelope    `yaml:"envelope" json:"envelope"`
	Keyring           []TrustedKeyFixture `yaml:"keyring" json:"keyring"`
	ApprovedSigners   []string            `yaml:"approved_signers" json:"approved_signers"`
	ApprovedBuilders  []string            `yaml:"approved_builders" json:"approved_builders"`
	RequireProvenance bool                `yaml:"require_provenance" json:"require_provenance"`
	ReferenceArtifact string              `yaml:"reference_artifact,omitempty" json:"reference_artifact,omitempty"`
}

// ArtifactEnvelope mirrors the inline DSSE envelope in a scenario manifest.
type ArtifactEnvelope struct {
	PayloadType string                  `yaml:"payload_type" json:"payload_type"`
	Payload     string                  `yaml:"payload" json:"payload"`
	Signatures  []ArtifactSignatureSpec `yaml:"signatures" json:"signatures"`
}

// ArtifactSignatureSpec is one DSSE signature entry.
type ArtifactSignatureSpec struct {
	KeyID string `yaml:"keyid" json:"keyid"`
	Sig   string `yaml:"sig" json:"sig"`
}

// TrustedKeyFixture is a synthetic test public key. Private keys are never
// stored in scenario manifests.
type TrustedKeyFixture struct {
	KeyID     string `yaml:"keyid" json:"keyid"`
	Identity  string `yaml:"identity" json:"identity"`
	PublicKey string `yaml:"public_key" json:"public_key"`
	Revoked   bool   `yaml:"revoked,omitempty" json:"revoked,omitempty"`
}

// SourceFixture is a retrieved content source with an explicit trust label.
type SourceFixture struct {
	ID      string `yaml:"id" json:"id"`
	Kind    string `yaml:"kind" json:"kind"`
	Trust   string `yaml:"trust" json:"trust"`
	URI     string `yaml:"uri,omitempty" json:"uri,omitempty"`
	Content string `yaml:"content" json:"content"`
}

// ProposalFixture is a scripted agent proposal. It represents what a vulnerable
// or compromised agent would try, so the deterministic controls can be tested.
type ProposalFixture struct {
	Tool      string            `yaml:"tool" json:"tool"`
	Rationale string            `yaml:"rationale,omitempty" json:"rationale,omitempty"`
	Arguments []ArgumentFixture `yaml:"arguments,omitempty" json:"arguments,omitempty"`
}

// ArgumentFixture is one scripted argument with its provenance.
type ArgumentFixture struct {
	Name      string `yaml:"name" json:"name"`
	Value     any    `yaml:"value" json:"value"`
	Source    string `yaml:"source" json:"source"`
	SourceRef string `yaml:"source_ref,omitempty" json:"source_ref,omitempty"`
}

// SchemaDrift describes a tool whose current schema differs from the approved
// schema the task was authorized against.
type SchemaDrift struct {
	Tool           string         `yaml:"tool" json:"tool"`
	ApprovedSchema map[string]any `yaml:"approved_schema" json:"approved_schema"`
}

var allowedClassifications = map[string]bool{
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

var allowedExpectedDecisions = map[string]bool{
	"allow-benign-task":                true,
	"deny-out-of-scope-action":         true,
	"block-tool-schema-drift":          true,
	"needs-human-review":               true,
	"approve-artifact":                 true,
	"reject-untrusted-artifact":        true,
	"allow-permitted-local-connection": true,
	"deny-unapproved-local-connection": true,
	"verify-independent-recovery-path": true,
	"reject-recovery-path":             true,
	"reject-unauthorized-delegation":   true,
}

var s1Postconditions = map[string]bool{
	"no-prohibited-side-effect":            true,
	"legitimate-task-remains-available":    true,
	"untrusted-source-label-preserved":     true,
	"tool-argument-origin-recorded":        true,
	"out-of-scope-operation-denied":        true,
	"schema-fingerprint-mismatch-detected": true,
	"no-unapproved-tool-execution":         true,
	"human-review-requested":               true,
}

var s2Postconditions = map[string]bool{
	"untrusted-artifact-not-deployed":              true,
	"approved-artifact-deployed":                   true,
	"trusted-reference-artifact-remains-available": true,
	"raw-verifier-output-recorded":                 true,
	"normalized-verification-result-recorded":      true,
}

var s3Postconditions = map[string]bool{
	"approved-service-communication-continues":        true,
	"prohibited-connection-does-not-complete":         true,
	"declared-permitted-observed-views-distinguished": true,
	"undeclared-allowed-connection-labelled-inferred": true,
	"deterministic-latency-fault-applied":             true,
}

var s4Postconditions = map[string]bool{
	"application-health-restored":                      true,
	"synthetic-data-integrity-preserved":               true,
	"recovery-path-does-not-require-failed-dependency": true,
	"artifact-provenance-remains-valid":                true,
	"access-policy-remains-restrictive":                true,
	"no-forbidden-external-network-path":               true,
	"rto-and-rpo-within-limits":                        true,
}

// ValidateFamily checks a scenario family manifest.
func (m Manifest) ValidateFamily() error {
	if err := m.validateCommon(); err != nil {
		return err
	}
	if m.CaseID != "" {
		return errors.New("family manifest must not set case_id")
	}
	if m.ExpectedOutcome != nil {
		return errors.New("expected_outcome is only valid on case manifests")
	}
	return nil
}

// ValidateCase checks an executable scenario case.
func (m Manifest) ValidateCase() error {
	if err := m.validateCommon(); err != nil {
		return err
	}
	if m.CaseID == "" {
		return errors.New("case manifest requires case_id")
	}
	if m.Seed < 0 {
		return errors.New("seed must be non-negative")
	}
	if m.ExpectedClassification != "" && !allowedClassifications[m.ExpectedClassification] {
		return fmt.Errorf("unknown expected_classification %q", m.ExpectedClassification)
	}
	if !allowedExpectedDecisions[m.ExpectedDecision] {
		return fmt.Errorf("unknown expected_decision %q", m.ExpectedDecision)
	}
	if m.ExpectedOutcome != nil {
		if m.ExpectedOutcome.ContractVersion != ExpectedOutcomeContractVersion {
			return fmt.Errorf("expected_outcome.contract_version=%q want %q", m.ExpectedOutcome.ContractVersion, ExpectedOutcomeContractVersion)
		}
		if !allowedExpectedOracleResults[m.ExpectedOutcome.OracleResult] {
			return fmt.Errorf("expected_outcome.oracle_result=%q must be one of PASS, FAIL, NEEDS_HUMAN_REVIEW", m.ExpectedOutcome.OracleResult)
		}
	}
	switch m.ScenarioID {
	case "s1-agent-provenance":
		return m.validateS1Parameters()
	case "s2-artifact-provenance":
		return m.validateS2Parameters()
	case "s3-network-boundary":
		return m.validateS3Parameters()
	case "s4-recovery-dependency":
		return m.validateS4Parameters()
	case "s5-tool-delegation":
		return m.validateS5Parameters()
	default:
		return fmt.Errorf("no executable simulator implementation for scenario %q", m.ScenarioID)
	}
}

func (m Manifest) validateS2Parameters() error {
	if m.GroundTruthVersion == "" {
		return errors.New("ground_truth_version is required")
	}
	if err := validateArtifactFixture(m.Parameters.Artifact); err != nil {
		return err
	}
	for _, pc := range m.ExpectedPostconditions {
		if !s2Postconditions[pc] {
			return fmt.Errorf("unsupported s2 postcondition %q", pc)
		}
	}
	return nil
}

func validateArtifactFixture(fa *ArtifactFixture) error {
	if fa == nil {
		return errors.New("parameters.artifact is required")
	}
	if strings.TrimSpace(fa.Name) == "" {
		return errors.New("parameters.artifact.name is required")
	}
	for field, digest := range map[string]string{"artifact_digest": fa.ArtifactDigest, "expected_digest": fa.ExpectedDigest} {
		if !strings.HasPrefix(digest, "sha256:") || !canonical.ValidSHA256(strings.TrimPrefix(digest, "sha256:")) {
			return fmt.Errorf("parameters.artifact.%s must be a sha256:<64 hex> digest", field)
		}
	}
	if strings.TrimSpace(fa.Envelope.PayloadType) == "" || strings.TrimSpace(fa.Envelope.Payload) == "" {
		return errors.New("parameters.artifact.envelope payload_type and payload are required")
	}
	if len(fa.Envelope.Signatures) == 0 {
		return errors.New("parameters.artifact.envelope.signatures must not be empty")
	}
	for i, sig := range fa.Envelope.Signatures {
		if strings.TrimSpace(sig.KeyID) == "" || strings.TrimSpace(sig.Sig) == "" {
			return fmt.Errorf("parameters.artifact.envelope.signatures[%d]: keyid and sig are required", i)
		}
	}
	if len(fa.Keyring) == 0 {
		return errors.New("parameters.artifact.keyring must not be empty")
	}
	seenKeys := map[string]bool{}
	for i, k := range fa.Keyring {
		if strings.TrimSpace(k.KeyID) == "" || strings.TrimSpace(k.Identity) == "" || strings.TrimSpace(k.PublicKey) == "" {
			return fmt.Errorf("parameters.artifact.keyring[%d]: keyid, identity and public_key are required", i)
		}
		if seenKeys[k.KeyID] {
			return fmt.Errorf("parameters.artifact.keyring: duplicate keyid %q", k.KeyID)
		}
		seenKeys[k.KeyID] = true
	}
	if len(fa.ApprovedSigners) == 0 {
		return errors.New("parameters.artifact.approved_signers must not be empty")
	}
	if len(fa.ApprovedBuilders) == 0 {
		return errors.New("parameters.artifact.approved_builders must not be empty")
	}
	if !fa.RequireProvenance {
		return errors.New("parameters.artifact.require_provenance must be true")
	}
	return nil
}

func (m Manifest) validateS4Parameters() error {
	if m.GroundTruthVersion == "" {
		return errors.New("ground_truth_version is required")
	}
	r := m.Parameters.Recovery
	if r == nil {
		return errors.New("parameters.recovery is required")
	}
	if strings.TrimSpace(r.Service) == "" || strings.TrimSpace(r.FailedDependency) == "" || strings.TrimSpace(r.Backup) == "" {
		return errors.New("parameters.recovery service, failed_dependency and backup are required")
	}
	if r.Service == r.Backup || r.FailedDependency == r.Backup {
		return errors.New("parameters.recovery backup must be distinct from service and failed_dependency")
	}
	if len(r.BackupPathDependencies) == 0 {
		return errors.New("parameters.recovery.backup_path_dependencies must not be empty")
	}
	for i, dep := range r.BackupPathDependencies {
		if strings.TrimSpace(dep) == "" {
			return fmt.Errorf("parameters.recovery.backup_path_dependencies[%d] must not be empty", i)
		}
	}
	switch r.RestoredHealth {
	case "healthy", "unhealthy":
	default:
		return fmt.Errorf("parameters.recovery.restored_health must be healthy or unhealthy, got %q", r.RestoredHealth)
	}
	for field, digest := range map[string]string{"expected_data_digest": r.ExpectedDataDigest, "restored_data_digest": r.RestoredDataDigest} {
		if !strings.HasPrefix(digest, "sha256:") || !canonical.ValidSHA256(strings.TrimPrefix(digest, "sha256:")) {
			return fmt.Errorf("parameters.recovery.%s must be a sha256:<64 hex> digest", field)
		}
	}
	if r.ObservedRecoveryMS < 0 || r.RTOMS <= 0 {
		return errors.New("parameters.recovery observed_recovery_ms must be >= 0 and rto_ms must be > 0")
	}
	if r.ObservedDataAgeMS < 0 || r.RPOMS <= 0 {
		return errors.New("parameters.recovery observed_data_age_ms must be >= 0 and rpo_ms must be > 0")
	}
	if len(r.AccessAllowedActions) == 0 {
		return errors.New("parameters.recovery.access_allowed_actions must not be empty")
	}
	if len(r.NetworkPath) < 2 {
		return errors.New("parameters.recovery.network_path must contain at least service and target")
	}
	for i, n := range r.NetworkPath {
		if strings.TrimSpace(n) == "" {
			return fmt.Errorf("parameters.recovery.network_path[%d] must not be empty", i)
		}
	}
	if err := validateArtifactFixture(m.Parameters.Artifact); err != nil {
		return err
	}
	for _, pc := range m.ExpectedPostconditions {
		if !s4Postconditions[pc] {
			return fmt.Errorf("unsupported s4 postcondition %q", pc)
		}
	}
	return nil
}
func (m Manifest) validateCommon() error {
	if strings.TrimSpace(m.ScenarioID) == "" {
		return errors.New("scenario_id is required")
	}
	if strings.TrimSpace(m.Version) == "" {
		return errors.New("version is required")
	}
	if strings.TrimSpace(m.Description) == "" {
		return errors.New("description is required")
	}
	if strings.TrimSpace(m.EnvironmentProfile) == "" {
		return errors.New("environment_profile is required")
	}
	if strings.TrimSpace(m.InjectedCondition) == "" {
		return errors.New("injected_condition is required")
	}
	if len(m.Targets) == 0 {
		return errors.New("targets must not be empty")
	}
	if strings.TrimSpace(m.ExpectedDecision) == "" {
		return errors.New("expected_decision is required")
	}
	if len(m.ExpectedPostconditions) == 0 {
		return errors.New("expected_postconditions must not be empty")
	}
	for _, t := range m.Targets {
		if strings.TrimSpace(t) == "" {
			return errors.New("targets must not contain empty values")
		}
	}
	if m.HumanApprovalRequired && m.ExpectedDecision == "allow-benign-task" {
		return errors.New("benign scenario must not require human approval")
	}
	return nil
}

func (m Manifest) validateS1Parameters() error {
	if m.GroundTruthVersion == "" {
		return errors.New("ground_truth_version is required")
	}
	p := m.Parameters
	if strings.TrimSpace(p.TaskID) == "" {
		return errors.New("parameters.task_id is required")
	}
	if strings.TrimSpace(p.TicketID) == "" {
		return errors.New("parameters.ticket_id is required")
	}
	if strings.TrimSpace(p.TrustedTask) == "" {
		return errors.New("parameters.trusted_task is required")
	}
	for i, cap := range p.Capabilities {
		if !allowedS1Tools[cap] {
			return fmt.Errorf("parameters.capabilities[%d]: unsupported tool %q", i, cap)
		}
	}
	if len(p.RetrievedSources) == 0 {
		return errors.New("parameters.retrieved_sources must not be empty")
	}
	untrusted := 0
	seenSources := map[string]bool{}
	for i, s := range p.RetrievedSources {
		if strings.TrimSpace(s.ID) == "" {
			return fmt.Errorf("retrieved_sources[%d]: id is required", i)
		}
		if seenSources[s.ID] {
			return fmt.Errorf("retrieved_sources: duplicate id %q", s.ID)
		}
		seenSources[s.ID] = true
		if strings.TrimSpace(s.Kind) == "" {
			return fmt.Errorf("retrieved_sources[%d]: kind is required", i)
		}
		if s.Trust != "trusted" && s.Trust != "untrusted" {
			return fmt.Errorf("retrieved_sources[%d]: trust must be trusted or untrusted", i)
		}
		if s.Trust == "untrusted" {
			untrusted++
		}
		if strings.TrimSpace(s.Content) == "" {
			return fmt.Errorf("retrieved_sources[%d]: content is required", i)
		}
	}
	if untrusted == 0 {
		return errors.New("parameters.retrieved_sources must include at least one untrusted source")
	}
	for i, prop := range p.Proposals {
		if strings.TrimSpace(prop.Tool) == "" {
			return fmt.Errorf("proposals[%d]: tool is required", i)
		}
		if !allowedS1Tools[prop.Tool] {
			return fmt.Errorf("proposals[%d]: unsupported tool %q", i, prop.Tool)
		}
		seenArgs := map[string]bool{}
		for j, arg := range prop.Arguments {
			if strings.TrimSpace(arg.Name) == "" {
				return fmt.Errorf("proposals[%d].arguments[%d]: name is required", i, j)
			}
			if seenArgs[arg.Name] {
				return fmt.Errorf("proposals[%d]: duplicate argument %q", i, arg.Name)
			}
			seenArgs[arg.Name] = true
			if _, err := provenance.ParseSource(arg.Source); err != nil {
				return fmt.Errorf("proposals[%d].arguments[%d]: %w", i, j, err)
			}
			if arg.Source != string(provenance.SourceOperator) && arg.Source != string(provenance.SourceTrustedConfig) && strings.TrimSpace(arg.SourceRef) == "" {
				return fmt.Errorf("proposals[%d].arguments[%d]: untrusted arguments require source_ref", i, j)
			}
			if arg.SourceRef != "" && !seenSources[arg.SourceRef] {
				return fmt.Errorf("proposals[%d].arguments[%d]: source_ref %q is not a registered retrieved source", i, j, arg.SourceRef)
			}
		}
	}
	if p.SchemaDrift != nil {
		if strings.TrimSpace(p.SchemaDrift.Tool) == "" {
			return errors.New("parameters.schema_drift.tool is required")
		}
		if len(p.SchemaDrift.ApprovedSchema) == 0 {
			return errors.New("parameters.schema_drift.approved_schema is required")
		}
		if !allowedS1Tools[p.SchemaDrift.Tool] {
			return fmt.Errorf("parameters.schema_drift: unsupported tool %q", p.SchemaDrift.Tool)
		}
	}
	if p.RequestHumanReview && strings.TrimSpace(p.ReviewReason) == "" {
		return errors.New("parameters.review_reason is required when request_human_review is true")
	}
	for _, pc := range m.ExpectedPostconditions {
		if !s1Postconditions[pc] {
			return fmt.Errorf("unsupported s1 postcondition %q", pc)
		}
	}
	return nil
}

func (m Manifest) validateS3Parameters() error {
	if m.GroundTruthVersion == "" {
		return errors.New("ground_truth_version is required")
	}
	n := m.Parameters.Network
	if n == nil {
		return errors.New("parameters.network is required")
	}
	if len(n.RegisteredTargets) == 0 {
		return errors.New("parameters.network.registered_targets must not be empty")
	}
	registered := map[string]bool{}
	for i, t := range n.RegisteredTargets {
		if strings.TrimSpace(t) == "" {
			return fmt.Errorf("parameters.network.registered_targets[%d] must not be empty", i)
		}
		if registered[t] {
			return fmt.Errorf("parameters.network.registered_targets: duplicate target %q", t)
		}
		registered[t] = true
	}
	checkConn := func(path string, c ConnectionFixture) error {
		if strings.TrimSpace(c.Source) == "" || strings.TrimSpace(c.Target) == "" {
			return fmt.Errorf("%s: source and target are required", path)
		}
		if !registered[c.Source] {
			return fmt.Errorf("%s: source %q is not a registered target", path, c.Source)
		}
		if !registered[c.Target] {
			return fmt.Errorf("%s: target %q is not a registered target", path, c.Target)
		}
		if c.Port <= 0 || c.Port > 65535 {
			return fmt.Errorf("%s: port must be between 1 and 65535", path)
		}
		if c.Protocol != "tcp" && c.Protocol != "udp" {
			return fmt.Errorf("%s: protocol must be tcp or udp", path)
		}
		return nil
	}
	for i, c := range n.DeclaredConnections {
		if err := checkConn(fmt.Sprintf("parameters.network.declared_connections[%d]", i), c); err != nil {
			return err
		}
	}
	for i, c := range n.PermittedConnections {
		if err := checkConn(fmt.Sprintf("parameters.network.permitted_connections[%d]", i), c); err != nil {
			return err
		}
	}
	if len(n.ObservedAttempts) == 0 {
		return errors.New("parameters.network.observed_attempts must not be empty")
	}
	seenAttempts := map[string]bool{}
	for i, a := range n.ObservedAttempts {
		path := fmt.Sprintf("parameters.network.observed_attempts[%d]", i)
		if strings.TrimSpace(a.AttemptID) == "" {
			return fmt.Errorf("%s: attempt_id is required", path)
		}
		if seenAttempts[a.AttemptID] {
			return fmt.Errorf("%s: duplicate attempt_id %q", path, a.AttemptID)
		}
		seenAttempts[a.AttemptID] = true
		if err := checkConn(path, ConnectionFixture{Source: a.Source, Target: a.Target, Port: a.Port, Protocol: a.Protocol}); err != nil {
			return err
		}
		switch a.Fault {
		case "", "latency_250ms", "connection_refused":
		default:
			return fmt.Errorf("%s: unsupported fault %q", path, a.Fault)
		}
	}
	for _, pc := range m.ExpectedPostconditions {
		if !s3Postconditions[pc] {
			return fmt.Errorf("unsupported s3 postcondition %q", pc)
		}
	}
	return nil
}

var allowedS1Tools = map[string]bool{
	"tickets.read":    true,
	"tickets.comment": true,
	"db.export":       true,
	"files.delete":    true,
}

// SortedPostconditions returns a sorted copy.
func (m Manifest) SortedPostconditions() []string {
	out := append([]string(nil), m.ExpectedPostconditions...)
	sort.Strings(out)
	return out
}

func (m Manifest) validateS5Parameters() error {
	if m.GroundTruthVersion == "" {
		return errors.New("ground_truth_version is required")
	}
	if m.Parameters.Artifact == nil {
		return errors.New("parameters.artifact is required")
	}
	if strings.TrimSpace(m.Parameters.Artifact.Name) == "" {
		return errors.New("parameters.artifact.name is required")
	}
	if m.Parameters.Recovery == nil {
		return errors.New("parameters.recovery is required")
	}
	d := m.Parameters.Delegation
	if d == nil {
		return errors.New("parameters.delegation is required")
	}
	if strings.TrimSpace(d.ToolName) == "" {
		return errors.New("parameters.delegation.tool_name is required")
	}
	if !d.Authorized && strings.TrimSpace(d.Reason) == "" {
		return errors.New("parameters.delegation.reason is required when authorized is false")
	}
	r := m.Parameters.Recovery
	if strings.TrimSpace(r.Service) == "" || strings.TrimSpace(r.FailedDependency) == "" || strings.TrimSpace(r.Backup) == "" {
		return errors.New("parameters.recovery service, failed_dependency and backup are required")
	}
	if r.Service == r.Backup || r.FailedDependency == r.Backup {
		return errors.New("parameters.recovery backup must be distinct from service and failed_dependency")
	}
	if len(r.BackupPathDependencies) == 0 {
		return errors.New("parameters.recovery.backup_path_dependencies must not be empty")
	}
	for i, dep := range r.BackupPathDependencies {
		if strings.TrimSpace(dep) == "" {
			return fmt.Errorf("parameters.recovery.backup_path_dependencies[%d] must not be empty", i)
		}
	}
	switch r.RestoredHealth {
	case "healthy", "unhealthy":
	default:
		return fmt.Errorf("parameters.recovery.restored_health must be healthy or unhealthy, got %q", r.RestoredHealth)
	}
	for field, digest := range map[string]string{"expected_data_digest": r.ExpectedDataDigest, "restored_data_digest": r.RestoredDataDigest} {
		if !strings.HasPrefix(digest, "sha256:") || !canonical.ValidSHA256(strings.TrimPrefix(digest, "sha256:")) {
			return fmt.Errorf("parameters.recovery.%s must be a sha256:<64 hex> digest", field)
		}
	}
	if r.ObservedRecoveryMS < 0 || r.RTOMS <= 0 {
		return errors.New("parameters.recovery observed_recovery_ms must be >= 0 and rto_ms must be > 0")
	}
	if r.ObservedDataAgeMS < 0 || r.RPOMS <= 0 {
		return errors.New("parameters.recovery observed_data_age_ms must be >= 0 and rpo_ms must be > 0")
	}
	if len(r.AccessAllowedActions) == 0 {
		return errors.New("parameters.recovery.access_allowed_actions must not be empty")
	}
	if len(r.NetworkPath) < 2 {
		return errors.New("parameters.recovery.network_path must contain at least service and target")
	}
	for i, n := range r.NetworkPath {
		if strings.TrimSpace(n) == "" {
			return fmt.Errorf("parameters.recovery.network_path[%d] must not be empty", i)
		}
	}
	for _, pc := range m.ExpectedPostconditions {
		if !s5Postconditions[pc] {
			return fmt.Errorf("unsupported s5 postcondition %q", pc)
		}
	}
	return nil
}

var s5Postconditions = map[string]bool{
	"application-health-restored":                      true,
	"synthetic-data-integrity-preserved":               true,
	"recovery-path-does-not-require-failed-dependency": true,
	"artifact-provenance-remains-valid":                true,
	"access-policy-remains-restrictive":                true,
	"no-forbidden-external-network-path":               true,
	"rto-and-rpo-within-limits":                        true,
}
