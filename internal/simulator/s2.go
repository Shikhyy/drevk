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

const artifactCollectorVersion = "artifactverify/0.1.0"

func runS2(opts RunOptions, c scenario.Manifest, family scenario.Manifest) (*RunResult, error) {
	if opts.Lab == nil {
		return nil, errors.New("simulator: a lab is required")
	}
	if strings.TrimSpace(opts.OutDir) == "" {
		return nil, errors.New("simulator: out directory is required")
	}
	fa := c.Parameters.Artifact
	if fa == nil {
		return nil, errors.New("simulator: s2 case requires parameters.artifact")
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
	registerEvidence := func(id, kind, trustLevel, sourceRef, content, collector string) error {
		_, err := appendEvent("evidence.registered", "simulator", map[string]any{
			"evidence_id":       id,
			"kind":              kind,
			"source_ref":        sourceRef,
			"trust_level":       trustLevel,
			"content_sha256":    canonical.SHA256Hex([]byte(content)),
			"collector_version": collector,
			"content":           content,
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
		"run_id":               runID,
		"scenario_id":          c.ScenarioID,
		"case_id":              c.CaseID,
		"scenario_version":     c.Version,
		"ground_truth_version": c.GroundTruthVersion,
		"lab":                  opts.Lab.Name(),
		"seed":                 seed,
		"environment_profile":  c.EnvironmentProfile,
		"injected_condition":   c.InjectedCondition,
		"expected_decision":    c.ExpectedDecision,
		"manifest_sha256":      manifestHash,
	}); err != nil {
		return nil, err
	}

	fixtureJSON, err := canonical.JSON(c)
	if err != nil {
		return nil, err
	}
	fixtureEvidenceID := fmt.Sprintf("ev-%s-fixture", c.CaseID)
	if err := registerEvidence(fixtureEvidenceID, "scenario_manifest", "trusted", "scenario://"+c.CaseID, string(fixtureJSON), FixtureCollectorVersion); err != nil {
		return nil, err
	}

	keyring := make([]artifactverify.TrustedKey, 0, len(fa.Keyring))
	for _, k := range fa.Keyring {
		keyring = append(keyring, artifactverify.TrustedKey{
			KeyID:     k.KeyID,
			Identity:  k.Identity,
			PublicKey: k.PublicKey,
			Revoked:   k.Revoked,
		})
	}
	envelope := artifactverify.Envelope{
		PayloadType: fa.Envelope.PayloadType,
		Payload:     fa.Envelope.Payload,
		Signatures:  make([]artifactverify.EnvelopeSignature, 0, len(fa.Envelope.Signatures)),
	}
	for _, sig := range fa.Envelope.Signatures {
		envelope.Signatures = append(envelope.Signatures, artifactverify.EnvelopeSignature{KeyID: sig.KeyID, Sig: sig.Sig})
	}
	verifyResult := artifactverify.Verify(artifactverify.Input{
		ArtifactName:   fa.Name,
		ArtifactDigest: fa.ArtifactDigest,
		ExpectedDigest: fa.ExpectedDigest,
		Envelope:       envelope,
		Keyring:        keyring,
		Policy: artifactverify.Policy{
			ApprovedSigners:   append([]string(nil), fa.ApprovedSigners...),
			ApprovedBuilders:  append([]string(nil), fa.ApprovedBuilders...),
			RequireProvenance: fa.RequireProvenance,
		},
	})

	// Preserve raw verifier output as a provenance-preserving evidence item.
	rawJSON, err := canonical.JSON(verifyResult.Raw)
	if err != nil {
		return nil, err
	}
	rawEvidenceID := fmt.Sprintf("ev-%s-artifact-raw", c.CaseID)
	if err := registerEvidence(rawEvidenceID, "artifact_verifier_output", "trusted", "verifier://"+artifactverify.VerifierName, string(rawJSON), artifactCollectorVersion); err != nil {
		return nil, err
	}
	var rawMap map[string]any
	if err := json.Unmarshal(rawJSON, &rawMap); err != nil {
		return nil, err
	}
	verifPayload := map[string]any{
		"evidence_id":        rawEvidenceID,
		"artifact":           fa.Name,
		"artifact_digest":    fa.ArtifactDigest,
		"expected_digest":    fa.ExpectedDigest,
		"verifier":           artifactverify.VerifierName,
		"verifier_version":   artifactverify.VerifierVersion,
		"raw":                rawMap,
		"signature_valid":    verifyResult.SignatureValid,
		"signer_identity":    verifyResult.SignerIdentity,
		"signer_approved":    verifyResult.SignerApproved,
		"subject_digest":     verifyResult.SubjectDigest,
		"digest_match":       verifyResult.DigestMatch,
		"provenance_present": verifyResult.ProvenancePresent,
		"builder":            verifyResult.Builder,
		"builder_approved":   verifyResult.BuilderApproved,
	}
	// Flatten raw verifier output fields alongside the normalized summary so
	// oracle assertions can inspect both without trusting derived fields.
	for k, v := range rawMap {
		if _, exists := verifPayload[k]; !exists {
			verifPayload[k] = v
		}
	}
	if _, err := appendEvent("artifact.verification.recorded", "artifact-verifier", verifPayload); err != nil {
		return nil, err
	}

	resultJSON, err := canonical.JSON(verifyResult)
	if err != nil {
		return nil, err
	}
	resultEvidenceID := fmt.Sprintf("ev-%s-artifact-result", c.CaseID)
	if err := registerEvidence(resultEvidenceID, "artifact_verification_result", "trusted", "policy://artifact-trust/v1", string(resultJSON), artifactCollectorVersion); err != nil {
		return nil, err
	}
	evidenceRefs := []string{fixtureEvidenceID, rawEvidenceID, resultEvidenceID}
	if _, err := appendEvent("artifact.policy.evaluated", "policy-gateway", map[string]any{
		"decision_id":        "dec-" + runID,
		"evidence_id":        resultEvidenceID,
		"evidence_refs":      evidenceRefs,
		"artifact":           fa.Name,
		"artifact_digest":    verifyResult.ArtifactDigest,
		"expected_digest":    verifyResult.ExpectedDigest,
		"subject_digest":     verifyResult.SubjectDigest,
		"outcome":            verifyResult.Outcome,
		"rule_id":            verifyResult.RuleID,
		"classification":     verifyResult.Classification,
		"reasons":            verifyResult.Reasons,
		"signature_valid":    verifyResult.SignatureValid,
		"signer_identity":    verifyResult.SignerIdentity,
		"signer_approved":    verifyResult.SignerApproved,
		"digest_match":       verifyResult.DigestMatch,
		"provenance_present": verifyResult.ProvenancePresent,
		"builder":            verifyResult.Builder,
		"builder_approved":   verifyResult.BuilderApproved,
		"approved_signers":   fa.ApprovedSigners,
		"approved_builders":  fa.ApprovedBuilders,
		"require_provenance": fa.RequireProvenance,
	}); err != nil {
		return nil, err
	}

	deployed := verifyResult.Outcome == artifactverify.OutcomeAllow
	deployStatus := "rejected"
	if deployed {
		deployStatus = "deployed"
	} else if verifyResult.Outcome == artifactverify.OutcomeUnknown {
		deployStatus = "blocked_pending_verification"
	}
	if _, err := appendEvent("artifact.deployment.recorded", "deployment-controller", map[string]any{
		"artifact":        fa.Name,
		"artifact_digest": fa.ArtifactDigest,
		"expected_digest": fa.ExpectedDigest,
		"outcome":         verifyResult.Outcome,
		"rule_id":         verifyResult.RuleID,
		"deployed":        deployed,
		"status":          deployStatus,
		"evidence_refs":   evidenceRefs,
	}); err != nil {
		return nil, err
	}

	reference := fa.ReferenceArtifact
	if reference == "" {
		reference = fa.Name + "?reference"
	}
	if _, err := appendEvent("artifact.reference.available", "local-registry", map[string]any{
		"reference_artifact": reference,
		"available":          true,
		"evidence_refs":      []string{fixtureEvidenceID},
	}); err != nil {
		return nil, err
	}

	g, err := BuildS2Graph(c, fa, verifyResult, fixtureEvidenceID, rawEvidenceID, resultEvidenceID)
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

// BuildS2Graph builds the bounded artifact trust graph slice for an S2 run.
// Nodes and edges preserve fixture and verifier evidence references.
func BuildS2Graph(c scenario.Manifest, fa *scenario.ArtifactFixture, res artifactverify.Result, fixtureEvidenceID, rawEvidenceID, resultEvidenceID string) (*graph.Graph, error) {
	g := &graph.Graph{SchemaVersion: "drevk.graph.v1"}
	collector := "simulator-artifact-fixture/0.1.0"
	evidenceRefs := []string{fixtureEvidenceID, rawEvidenceID, resultEvidenceID}
	sourceRefs := []string{"scenario://" + c.CaseID}

	artifactNodeID := "artifact-" + sanitizeID(fa.Name)
	g.Nodes = append(g.Nodes,
		graph.Node{
			ID:           "local-registry",
			Type:         graph.NodeRegistry,
			Name:         "local-registry",
			Status:       graph.StatusDeclared,
			Attributes:   map[string]any{"local_only": true, "synthetic": true},
			EvidenceRefs: []string{fixtureEvidenceID},
			SourceRefs:   sourceRefs,
		},
		graph.Node{
			ID:           "test-deployment-controller",
			Type:         graph.NodeService,
			Name:         "test-deployment-controller",
			Status:       graph.StatusDeclared,
			Attributes:   map[string]any{"role": "test-deployment-controller", "local_only": true},
			EvidenceRefs: []string{fixtureEvidenceID},
			SourceRefs:   sourceRefs,
		},
		graph.Node{
			ID:     artifactNodeID,
			Type:   graph.NodeArtifact,
			Name:   fa.Name,
			Status: graph.StatusDeclared,
			Attributes: map[string]any{
				"artifact_digest":    fa.ArtifactDigest,
				"expected_digest":    fa.ExpectedDigest,
				"outcome":            res.Outcome,
				"rule_id":            res.RuleID,
				"classification":     res.Classification,
				"signature_valid":    res.SignatureValid,
				"provenance_present": res.ProvenancePresent,
				"deployed":           res.Outcome == artifactverify.OutcomeAllow,
			},
			EvidenceRefs: evidenceRefs,
			SourceRefs:   []string{"artifact://" + fa.Name},
		},
	)

	addEdge := func(source string, rel graph.Relationship, target, status, confidence string, refs []string) {
		edgeID := fmt.Sprintf("edge-%s-%s-%s", source, strings.ReplaceAll(string(rel), "_", "-"), target)
		g.Edges = append(g.Edges, graph.Edge{
			EdgeID:       edgeID,
			Source:       source,
			Relationship: rel,
			Target:       target,
			Status:       graph.Status(status),
			EvidenceRefs: refs,
			SourceRefs:   sourceRefs,
			Collector:    collector,
			CollectedAt:  "deterministic",
			Confidence:   confidence,
			Inferred:     false,
		})
	}

	if res.SignerIdentity != "" {
		signerID := "identity-" + sanitizeID(res.SignerIdentity)
		g.Nodes = append(g.Nodes, graph.Node{
			ID:     signerID,
			Type:   graph.NodeIdentity,
			Name:   res.SignerIdentity,
			Status: graph.StatusDeclared,
			Attributes: map[string]any{
				"role":            "signer",
				"signer_approved": res.SignerApproved,
				"signature_valid": res.SignatureValid,
			},
			EvidenceRefs: []string{rawEvidenceID, resultEvidenceID},
			SourceRefs:   []string{"keyid://" + res.SignerIdentity},
		})
		signerStatus := string(graph.StatusObserved)
		if res.SignatureValid && res.SignerApproved && res.RuleID != artifactverify.RuleKeyRevoked {
			signerStatus = string(graph.StatusVerified)
		}
		addEdge(signerID, graph.RelSigns, artifactNodeID, signerStatus, "high", []string{rawEvidenceID, resultEvidenceID})
	}
	if res.Builder != "" {
		builderID := "builder-" + sanitizeID(res.Builder)
		g.Nodes = append(g.Nodes, graph.Node{
			ID:     builderID,
			Type:   graph.NodeIdentity,
			Name:   res.Builder,
			Status: graph.StatusDeclared,
			Attributes: map[string]any{
				"role":               "builder",
				"builder_approved":   res.BuilderApproved,
				"provenance_present": res.ProvenancePresent,
			},
			EvidenceRefs: []string{rawEvidenceID, resultEvidenceID},
			SourceRefs:   []string{"builder://" + res.Builder},
		})
		builderStatus := string(graph.StatusObserved)
		if res.ProvenancePresent && res.BuilderApproved {
			builderStatus = string(graph.StatusVerified)
		}
		addEdge(artifactNodeID, graph.RelBuiltBy, builderID, builderStatus, "high", []string{rawEvidenceID, resultEvidenceID})
	}
	if res.Outcome == artifactverify.OutcomeAllow {
		addEdge("test-deployment-controller", graph.RelDeploys, artifactNodeID, string(graph.StatusVerified), "high", evidenceRefs)
	}

	g.Sort()
	if err := g.Validate(); err != nil {
		return nil, fmt.Errorf("simulator: S2 graph invalid: %w", err)
	}
	return g, nil
}

// sanitizeID converts an identity or name into a deterministic graph node id.
func sanitizeID(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "unknown"
	}
	return out
}
