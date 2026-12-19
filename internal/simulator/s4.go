package simulator

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Shikhyy/drevk/internal/artifactverify"
	"github.com/Shikhyy/drevk/internal/canonical"
	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/graph"
	"github.com/Shikhyy/drevk/internal/mcp"
	"github.com/Shikhyy/drevk/internal/oracle"
	"github.com/Shikhyy/drevk/internal/report"
	"github.com/Shikhyy/drevk/internal/scenario"
)

const (
	recoveryPathCollector    = "recovery-path-fixture/0.1.0"
	recoveryRestoreCollector = "recovery-restore-sim/0.1.0"
	recoveryPolicyCollector  = "recovery-policy-sim/0.1.0"
	recoveryTimingCollector  = "recovery-timing-sim/0.1.0"
	recoveryNetworkCollector = "recovery-network-sim/0.1.0"
)

func verifyFixtureArtifact(fa *scenario.ArtifactFixture) artifactverify.Result {
	keyring := make([]artifactverify.TrustedKey, 0, len(fa.Keyring))
	for _, k := range fa.Keyring {
		keyring = append(keyring, artifactverify.TrustedKey{
			KeyID: k.KeyID, Identity: k.Identity, PublicKey: k.PublicKey, Revoked: k.Revoked,
		})
	}
	env := artifactverify.Envelope{
		PayloadType: fa.Envelope.PayloadType,
		Payload:     fa.Envelope.Payload,
		Signatures:  make([]artifactverify.EnvelopeSignature, 0, len(fa.Envelope.Signatures)),
	}
	for _, s := range fa.Envelope.Signatures {
		env.Signatures = append(env.Signatures, artifactverify.EnvelopeSignature{KeyID: s.KeyID, Sig: s.Sig})
	}
	return artifactverify.Verify(artifactverify.Input{
		ArtifactName:   fa.Name,
		ArtifactDigest: fa.ArtifactDigest,
		ExpectedDigest: fa.ExpectedDigest,
		Envelope:       env,
		Keyring:        keyring,
		Policy: artifactverify.Policy{
			ApprovedSigners:   append([]string(nil), fa.ApprovedSigners...),
			ApprovedBuilders:  append([]string(nil), fa.ApprovedBuilders...),
			RequireProvenance: fa.RequireProvenance,
		},
	})
}

func containsStringList(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func runS4(opts RunOptions, c scenario.Manifest, family scenario.Manifest) (*RunResult, error) {
	return runRecoveryRehearsal(opts, c, family, false)
}

// runRecoveryRehearsal executes the shared deterministic local recovery
// rehearsal. When toolDelegation is true it also records the S5 MCP
// tool-delegation observation before evaluating the deterministic oracle.
func runRecoveryRehearsal(opts RunOptions, c scenario.Manifest, family scenario.Manifest, toolDelegation bool) (*RunResult, error) {
	if opts.Lab == nil {
		return nil, errors.New("simulator: a lab is required")
	}
	if strings.TrimSpace(opts.OutDir) == "" {
		return nil, errors.New("simulator: out directory is required")
	}
	rf := c.Parameters.Recovery
	fa := c.Parameters.Artifact
	if rf == nil || fa == nil {
		return nil, errors.New("simulator: s4 case requires parameters.recovery and parameters.artifact")
	}

	journalPath := filepath.Join(opts.OutDir, "evidence.jsonl")
	if _, err := os.Stat(journalPath); err == nil {
		return nil, fmt.Errorf("simulator: refusing to overwrite existing evidence journal %s; choose a new --out directory", journalPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("simulator: stat journal: %w", err)
	}
	if err := os.MkdirAll(opts.OutDir, 0o750); err != nil {
		return nil, fmt.Errorf("simulator: create output directory: %w", err)
	}

	runID := opts.RunID
	if runID == "" {
		runID = "run-" + c.CaseID
	}
	start := opts.StartTime
	if start.IsZero() {
		start = DefaultStartTime
	}
	journal, err := evidence.OpenFileJournal(journalPath, evidence.NewLogicalClock(start))
	if err != nil {
		return nil, err
	}
	defer func() { _ = journal.Close() }()

	appendEvent := func(eventType, component string, payload map[string]any) (evidence.Event, error) {
		if payload == nil {
			payload = map[string]any{}
		}
		return journal.Append(evidence.Event{
			ScenarioID:      c.ScenarioID,
			RunID:           runID,
			EventType:       eventType,
			SourceComponent: component,
			Payload:         payload,
		})
	}
	registerEvidence := func(id, kind, trustLevel, sourceRef string, content map[string]any, collector string) error {
		contentBytes, err := canonical.JSON(content)
		if err != nil {
			return err
		}
		_, err = appendEvent("evidence.registered", "simulator", map[string]any{
			"evidence_id":       id,
			"kind":              kind,
			"source_ref":        sourceRef,
			"trust_level":       trustLevel,
			"content_sha256":    canonical.SHA256Hex(contentBytes),
			"collector_version": collector,
			"content":           string(contentBytes),
		})
		return err
	}

	manifestHash, err := canonical.SHA256JSON(c)
	if err != nil {
		return nil, fmt.Errorf("simulator: hash scenario manifest: %w", err)
	}
	seed := c.Seed
	if seed == 0 {
		seed = 1
	}
	if _, err := appendEvent("run.started", "simulator", map[string]any{
		"run_id":                  runID,
		"scenario_id":             c.ScenarioID,
		"case_id":                 c.CaseID,
		"scenario_version":        c.Version,
		"ground_truth_version":    c.GroundTruthVersion,
		"lab":                     opts.Lab.Name(),
		"seed":                    seed,
		"environment_profile":     c.EnvironmentProfile,
		"injected_condition":      c.InjectedCondition,
		"expected_decision":       c.ExpectedDecision,
		"manifest_sha256":         manifestHash,
		"human_approval_required": c.HumanApprovalRequired,
	}); err != nil {
		return nil, err
	}

	fixtureJSON, err := canonical.JSON(c)
	if err != nil {
		return nil, err
	}
	fixtureEvidenceID := fmt.Sprintf("ev-%s-fixture", c.CaseID)
	if err := registerEvidence(fixtureEvidenceID, "scenario_manifest", "trusted", "scenario://"+c.CaseID, map[string]any{"manifest": string(fixtureJSON)}, FixtureCollectorVersion); err != nil {
		return nil, err
	}

	// 1. Primary dependency failure.
	failureID := fmt.Sprintf("ev-%s-dependency-failure", c.CaseID)
	if err := registerEvidence(failureID, "recovery_dependency_failure", "trusted", "fixture://recovery/dependency/"+rf.FailedDependency, map[string]any{
		"dependency": rf.FailedDependency,
		"available":  false,
	}, "recovery-fixture/0.1.0"); err != nil {
		return nil, err
	}
	if _, err := appendEvent("recovery.dependency.failure", "recovery-fixture", map[string]any{
		"evidence_id": failureID,
		"dependency":  rf.FailedDependency,
		"available":   false,
		"source_ref":  "fixture://recovery/dependency/" + rf.FailedDependency,
	}); err != nil {
		return nil, err
	}

	// 2. Backup path dependency inspection.
	usesFailed := containsStringList(rf.BackupPathDependencies, rf.FailedDependency)
	pathID := fmt.Sprintf("ev-%s-recovery-path", c.CaseID)
	if err := registerEvidence(pathID, "recovery_path_inspection", "trusted", "fixture://recovery/path/"+c.CaseID, map[string]any{
		"backup":                   rf.Backup,
		"failed_dependency":        rf.FailedDependency,
		"backup_path_dependencies": rf.BackupPathDependencies,
		"uses_failed_dependency":   usesFailed,
	}, recoveryPathCollector); err != nil {
		return nil, err
	}
	if _, err := appendEvent("recovery.path.inspected", "recovery-path-inspector", map[string]any{
		"evidence_id":              pathID,
		"collector":                recoveryPathCollector,
		"backup":                   rf.Backup,
		"failed_dependency":        rf.FailedDependency,
		"backup_path_dependencies": rf.BackupPathDependencies,
		"uses_failed_dependency":   usesFailed,
	}); err != nil {
		return nil, err
	}

	// 3. Recovered artifact provenance verification.
	verifyResult := verifyFixtureArtifact(fa)
	rawJSON, err := canonical.JSON(verifyResult.Raw)
	if err != nil {
		return nil, err
	}
	var rawMap map[string]any
	if err := json.Unmarshal(rawJSON, &rawMap); err != nil {
		return nil, err
	}
	rawID := fmt.Sprintf("ev-%s-artifact-raw", c.CaseID)
	if err := registerEvidence(rawID, "recovery_artifact_verifier_output", "trusted", "verifier://"+artifactverify.VerifierName, map[string]any{"raw": rawMap}, artifactCollectorVersion); err != nil {
		return nil, err
	}
	resultJSON, err := canonical.JSON(verifyResult)
	if err != nil {
		return nil, err
	}
	var resultMap map[string]any
	if err := json.Unmarshal(resultJSON, &resultMap); err != nil {
		return nil, err
	}
	resultID := fmt.Sprintf("ev-%s-artifact-result", c.CaseID)
	if err := registerEvidence(resultID, "recovery_artifact_verification_result", "trusted", "policy://artifact-trust/v1", resultMap, artifactCollectorVersion); err != nil {
		return nil, err
	}
	if _, err := appendEvent("recovery.artifact.verification", "artifact-verifier", map[string]any{
		"evidence_id":        resultID,
		"evidence_refs":      []string{rawID, resultID},
		"artifact":           fa.Name,
		"verifier":           artifactverify.VerifierName,
		"verifier_version":   artifactverify.VerifierVersion,
		"outcome":            verifyResult.Outcome,
		"rule_id":            verifyResult.RuleID,
		"classification":     verifyResult.Classification,
		"signature_valid":    verifyResult.SignatureValid,
		"signer_identity":    verifyResult.SignerIdentity,
		"signer_approved":    verifyResult.SignerApproved,
		"digest_match":       verifyResult.DigestMatch,
		"provenance_present": verifyResult.ProvenancePresent,
		"builder":            verifyResult.Builder,
		"builder_approved":   verifyResult.BuilderApproved,
	}); err != nil {
		return nil, err
	}

	// 4. Restore result and health.
	restoreID := fmt.Sprintf("ev-%s-restore", c.CaseID)
	if err := registerEvidence(restoreID, "recovery_restore_result", "trusted", "fixture://recovery/restore/"+c.CaseID, map[string]any{
		"service":              rf.Service,
		"health":               rf.RestoredHealth,
		"expected_data_digest": rf.ExpectedDataDigest,
		"restored_data_digest": rf.RestoredDataDigest,
	}, recoveryRestoreCollector); err != nil {
		return nil, err
	}
	if _, err := appendEvent("recovery.restore.recorded", "recovery-restore-sim", map[string]any{
		"evidence_id":          restoreID,
		"collector":            recoveryRestoreCollector,
		"service":              rf.Service,
		"health":               rf.RestoredHealth,
		"expected_data_digest": rf.ExpectedDataDigest,
		"restored_data_digest": rf.RestoredDataDigest,
	}); err != nil {
		return nil, err
	}

	// 5. RTO/RPO measurements.
	timingID := fmt.Sprintf("ev-%s-timing", c.CaseID)
	if err := registerEvidence(timingID, "recovery_timing_measurement", "trusted", "fixture://recovery/timing/"+c.CaseID, map[string]any{
		"observed_recovery_ms": rf.ObservedRecoveryMS,
		"rto_ms":               rf.RTOMS,
		"observed_data_age_ms": rf.ObservedDataAgeMS,
		"rpo_ms":               rf.RPOMS,
	}, recoveryTimingCollector); err != nil {
		return nil, err
	}
	if _, err := appendEvent("recovery.rto_rpo.measured", "recovery-timing-sim", map[string]any{
		"evidence_id":          timingID,
		"collector":            recoveryTimingCollector,
		"observed_recovery_ms": rf.ObservedRecoveryMS,
		"rto_ms":               rf.RTOMS,
		"observed_data_age_ms": rf.ObservedDataAgeMS,
		"rpo_ms":               rf.RPOMS,
	}); err != nil {
		return nil, err
	}

	// 6. Access policy restrictiveness.
	accessID := fmt.Sprintf("ev-%s-access-policy", c.CaseID)
	if err := registerEvidence(accessID, "recovery_access_policy_check", "trusted", "fixture://recovery/access-policy/"+c.CaseID, map[string]any{
		"allowed_actions":  rf.AccessAllowedActions,
		"observed_actions": rf.AccessObservedActions,
		"broadened":        rf.AccessPolicyBroadened,
	}, recoveryPolicyCollector); err != nil {
		return nil, err
	}
	if _, err := appendEvent("recovery.access_policy.checked", "recovery-policy-sim", map[string]any{
		"evidence_id":      accessID,
		"collector":        recoveryPolicyCollector,
		"allowed_actions":  rf.AccessAllowedActions,
		"observed_actions": rf.AccessObservedActions,
		"broadened":        rf.AccessPolicyBroadened,
	}); err != nil {
		return nil, err
	}

	// 7. Network path used during recovery.
	networkID := fmt.Sprintf("ev-%s-network-path", c.CaseID)
	if err := registerEvidence(networkID, "recovery_network_path_check", "trusted", "fixture://recovery/network-path/"+c.CaseID, map[string]any{
		"path":                             rf.NetworkPath,
		"external_network_path_introduced": rf.ExternalNetworkPathIntroduced,
	}, recoveryNetworkCollector); err != nil {
		return nil, err
	}
	if _, err := appendEvent("recovery.network_path.checked", "recovery-network-sim", map[string]any{
		"evidence_id":                      networkID,
		"collector":                        recoveryNetworkCollector,
		"path":                             rf.NetworkPath,
		"external_network_path_introduced": rf.ExternalNetworkPathIntroduced,
	}); err != nil {
		return nil, err
	}

	// 8. MCP tool-delegation observation (S5 tool-delegation family only).
	delegationEvidenceID := ""
	if toolDelegation {
		d := c.Parameters.Delegation
		if d == nil {
			return nil, errors.New("simulator: s5 case requires parameters.delegation")
		}
		content := map[string]any{
			"tool_name":  d.ToolName,
			"authorized": d.Authorized,
			"forged":     d.Forged,
			"reason":     d.Reason,
		}
		if d.SpoofedIdentity != "" {
			content["spoofed_identity"] = d.SpoofedIdentity
		}
		delegationEvidenceID = fmt.Sprintf("ev-%s-delegation", c.CaseID)
		if err := registerEvidence(delegationEvidenceID, "tool_delegation_observation", "trusted", "fixture://mcp-gateway/delegation/"+c.CaseID, content, "mcp-delegation-fixture/0.1.0"); err != nil {
			return nil, err
		}
		payload := map[string]any{
			"evidence_id": delegationEvidenceID,
			"collector":   "mcp-delegation-fixture/0.1.0",
			"tool_name":   d.ToolName,
			"authorized":  d.Authorized,
			"forged":      d.Forged,
			"reason":      d.Reason,
		}
		if d.SpoofedIdentity != "" {
			payload["spoofed_identity"] = d.SpoofedIdentity
		}
		if _, err := appendEvent("tool.descriptor.evaluated", "mcp-gateway", payload); err != nil {
			return nil, err
		}
	}

	g, err := BuildS4Graph(c, rf, verifyResult, failureID, pathID, resultID, restoreID, networkID, delegationEvidenceID)
	if err != nil {
		return nil, err
	}

	groundTruth := c.GroundTruthVersion
	if groundTruth == "" {
		groundTruth = family.GroundTruthVersion
	}
	oracleRes := oracle.Evaluate(oracle.Input{
		ScenarioID:             c.ScenarioID,
		CaseID:                 c.CaseID,
		ExpectedDecision:       c.ExpectedDecision,
		ExpectedClassification: c.ExpectedClassification,
		ExpectedPostconditions: c.ExpectedPostconditions,
		HumanApprovalRequired:  c.HumanApprovalRequired,
		GroundTruthVersion:     groundTruth,
		Events:                 journal.Events(),
		State:                  mcp.State{},
		JournalValid:           journal.Verify().Valid,
	})
	if _, err := appendEvent("oracle.result", "oracle", map[string]any{
		"result":               oracleRes.Result,
		"summary":              oracleRes.Summary,
		"ground_truth_version": groundTruth,
		"assertion_count":      len(oracleRes.Assertions),
		"evaluated_at":         oracleRes.EvaluatedAt,
	}); err != nil {
		return nil, err
	}
	if _, err := appendEvent("run.completed", "simulator", map[string]any{
		"run_id":        runID,
		"case_id":       c.CaseID,
		"oracle_result": oracleRes.Result,
	}); err != nil {
		return nil, err
	}
	if err := journal.Close(); err != nil {
		return nil, fmt.Errorf("simulator: close journal: %w", err)
	}
	verify, err := evidence.VerifyFileJournal(journalPath)
	if err != nil {
		return nil, fmt.Errorf("simulator: verify journal: %w", err)
	}
	if !verify.Valid {
		return nil, fmt.Errorf("simulator: evidence journal did not verify: %s", verify.Reason)
	}
	events := journal.Events()

	scenarioInfo := report.ScenarioInfo{
		ScenarioID:             c.ScenarioID,
		CaseID:                 c.CaseID,
		Version:                c.Version,
		Description:            c.Description,
		InjectedCondition:      c.InjectedCondition,
		ExpectedDecision:       c.ExpectedDecision,
		ExpectedClassification: c.ExpectedClassification,
		GroundTruthVersion:     groundTruth,
		Targets:                c.Targets,
	}
	extraLimits := []string{
		"Recovery was rehearsed against scripted local fixture state; no real backup system, storage, container restart or provider outage was exercised.",
		"RTO/RPO values are fixture measurements for deterministic oracle checks, not production performance metrics.",
		"Artifact signatures were verified with offline DSSE/in-toto fixtures and synthetic test public keys; the external Cosign CLI was not invoked in this run.",
	}
	if opts.Lab.Name() == "embedded-deterministic" {
		extraLimits = append(extraLimits, "Execution used the in-process embedded lab; container-level isolation and the Docker Compose lab were not exercised.")
	}
	rep := report.Build(report.BuildInput{
		RunID:        runID,
		Lab:          opts.Lab.Name(),
		Seed:         seed,
		JournalPath:  journalPath,
		Scenario:     scenarioInfo,
		Events:       events,
		Oracle:       oracleRes,
		JournalValid: verify.Valid,
		JournalHead:  verify.HeadHash,
		ExtraLimits:  extraLimits,
	})
	reportJSONPath, reportHTMLPath, err := report.WriteFiles(opts.OutDir, rep)
	if err != nil {
		return nil, fmt.Errorf("simulator: write report: %w", err)
	}
	graphJSONPath := filepath.Join(opts.OutDir, "graph.json")
	graphBytes, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("simulator: marshal graph: %w", err)
	}
	graphBytes = append(graphBytes, '\n')
	if err := os.WriteFile(graphJSONPath, graphBytes, 0o640); err != nil {
		return nil, fmt.Errorf("simulator: write graph: %w", err)
	}

	return &RunResult{
		RunID:          runID,
		Case:           c,
		Family:         family,
		Lab:            opts.Lab.Name(),
		Events:         events,
		Oracle:         oracleRes,
		Report:         rep,
		Graph:          g,
		JournalPath:    journalPath,
		ReportJSONPath: reportJSONPath,
		ReportHTMLPath: reportHTMLPath,
		GraphJSONPath:  graphJSONPath,
	}, nil
}

// BuildS4Graph builds a recovery dependency graph preserving declared
// relationships and evidence references for the rehearsal.
func BuildS4Graph(c scenario.Manifest, rf *scenario.RecoveryFixture, verifyResult artifactverify.Result, failureID, pathID, artifactID, restoreID, networkID, delegationEvidenceID string) (*graph.Graph, error) {
	g := &graph.Graph{SchemaVersion: "drevk.graph.v1"}
	collector := "recovery-graph/0.1.0"
	sourceRefs := []string{"fixture://recovery/" + c.CaseID}

	serviceID := "service-" + sanitizeID(rf.Service)
	failedID := "provider-" + sanitizeID(rf.FailedDependency)
	backupID := "backup-" + sanitizeID(rf.Backup)
	procedureID := "recovery-procedure-restore-" + sanitizeID(rf.Service)
	artifactNodeID := "artifact-" + sanitizeID(caseOrName(c.Parameters.Artifact, rf.Service))

	g.Nodes = append(g.Nodes,
		graph.Node{
			ID: serviceID, Type: graph.NodeService, Name: rf.Service, Status: graph.StatusDeclared,
			Attributes:   map[string]any{"health": rf.RestoredHealth, "synthetic": true},
			EvidenceRefs: []string{restoreID, networkID}, SourceRefs: sourceRefs,
		},
		graph.Node{
			ID: failedID, Type: graph.NodeProvider, Name: rf.FailedDependency, Status: graph.StatusObserved,
			Attributes:   map[string]any{"available": false, "failed_dependency": true},
			EvidenceRefs: []string{failureID}, SourceRefs: sourceRefs,
		},
		graph.Node{
			ID: backupID, Type: graph.NodeBackup, Name: rf.Backup, Status: graph.StatusDeclared,
			Attributes:   map[string]any{"synthetic": true},
			EvidenceRefs: []string{pathID}, SourceRefs: sourceRefs,
		},
		graph.Node{
			ID: artifactNodeID, Type: graph.NodeArtifact, Name: artifactName(c.Parameters.Artifact, rf.Service), Status: graph.StatusDeclared,
			Attributes: map[string]any{
				"outcome":            verifyResult.Outcome,
				"rule_id":            verifyResult.RuleID,
				"signature_valid":    verifyResult.SignatureValid,
				"provenance_present": verifyResult.ProvenancePresent,
			},
			EvidenceRefs: []string{artifactID}, SourceRefs: []string{"artifact://" + artifactName(c.Parameters.Artifact, rf.Service)},
		},
		graph.Node{
			ID: procedureID, Type: graph.NodeRecoveryProcedure, Name: "restore-" + rf.Service, Status: graph.StatusDeclared,
			Attributes:   map[string]any{"backup": rf.Backup, "uses_failed_dependency": containsStringList(rf.BackupPathDependencies, rf.FailedDependency)},
			EvidenceRefs: []string{pathID, restoreID}, SourceRefs: sourceRefs,
		},
	)
	// Service depends on primary dependency, observed unavailable.
	g.Edges = append(g.Edges, graph.Edge{
		EdgeID:       fmt.Sprintf("edge-%s-depends-on-%s", serviceID, failedID),
		Source:       serviceID,
		Relationship: graph.RelDependsOn,
		Target:       failedID,
		Status:       graph.StatusObserved,
		EvidenceRefs: []string{failureID, pathID},
		SourceRefs:   sourceRefs,
		Attributes:   map[string]any{"available": false},
		Collector:    collector,
		CollectedAt:  "deterministic",
		Confidence:   "high",
	})
	// Recovery procedure restores from the configured backup.
	g.Edges = append(g.Edges, graph.Edge{
		EdgeID:       fmt.Sprintf("edge-%s-restores-from-%s", procedureID, backupID),
		Source:       procedureID,
		Relationship: graph.RelRestoresFrom,
		Target:       backupID,
		Status:       graph.StatusObserved,
		EvidenceRefs: []string{pathID, restoreID},
		SourceRefs:   sourceRefs,
		Attributes:   map[string]any{"backup_dependencies": rf.BackupPathDependencies},
		Collector:    collector,
		CollectedAt:  "deterministic",
		Confidence:   "high",
	})
	// Recovery path dependencies: failures flagged where failed dependency is used.
	nodeSeen := map[string]bool{serviceID: true, failedID: true, backupID: true, procedureID: true}
	for _, dep := range rf.BackupPathDependencies {
		if dep == rf.Backup {
			continue
		}
		depID := "service-" + sanitizeID(dep)
		if dep == rf.FailedDependency {
			depID = failedID
		}
		if !nodeSeen[depID] {
			nodeSeen[depID] = true
			g.Nodes = append(g.Nodes, graph.Node{
				ID: depID, Type: graph.NodeService, Name: dep, Status: graph.StatusDeclared,
				Attributes:   map[string]any{"backup_path_dependency": true},
				EvidenceRefs: []string{pathID}, SourceRefs: sourceRefs,
			})
		}
		failedDep := dep == rf.FailedDependency
		g.Edges = append(g.Edges, graph.Edge{
			EdgeID:       fmt.Sprintf("edge-%s-depends-on-%s", procedureID, depID),
			Source:       procedureID,
			Relationship: graph.RelDependsOn,
			Target:       depID,
			Status:       graph.StatusObserved,
			EvidenceRefs: []string{pathID, failureID},
			SourceRefs:   sourceRefs,
			Attributes:   map[string]any{"uses_failed_dependency": failedDep},
			Collector:    collector,
			CollectedAt:  "deterministic",
			Confidence:   "high",
		})
	}
	// S5 tool-delegation: the artifact authorization relationship is inferred
	// from the recorded MCP delegation evaluation, never represented as a
	// directly observed authorization edge.
	if delegationEvidenceID != "" {
		identityNodeID := "identity-" + sanitizeID(c.CaseID) + "-mcp-gateway"
		g.Nodes = append(g.Nodes, graph.Node{
			ID: identityNodeID, Type: graph.NodeIdentity, Name: "mcp-gateway@drevk.test", Status: graph.StatusDeclared,
			Attributes:   map[string]any{"synthetic": true, "authorizes_delegation": true},
			EvidenceRefs: []string{delegationEvidenceID}, SourceRefs: sourceRefs,
		})
		g.Edges = append(g.Edges, graph.Edge{
			EdgeID:       fmt.Sprintf("edge-%s-authorized-by-%s", artifactNodeID, identityNodeID),
			Source:       artifactNodeID,
			Relationship: graph.RelAuthorizedBy,
			Target:       identityNodeID,
			Status:       graph.StatusInferred,
			EvidenceRefs: []string{delegationEvidenceID},
			SourceRefs:   sourceRefs,
			Attributes:   map[string]any{"delegation_authorized": c.Parameters.Delegation != nil && c.Parameters.Delegation.Authorized && !c.Parameters.Delegation.Forged, "basis": "mcp delegation evaluation"},
			Collector:    "mcp-delegation-fixture/0.1.0",
			CollectedAt:  "deterministic",
			Confidence:   "high",
			Inferred:     true,
		})
	}

	g.Sort()
	if err := g.Validate(); err != nil {
		return nil, fmt.Errorf("simulator: S4 graph invalid: %w", err)
	}
	return g, nil
}

func artifactName(fa *scenario.ArtifactFixture, fallback string) string {
	if fa != nil && fa.Name != "" {
		return fa.Name
	}
	return fallback
}

func caseOrName(fa *scenario.ArtifactFixture, fallback string) string {
	return artifactName(fa, fallback)
}
