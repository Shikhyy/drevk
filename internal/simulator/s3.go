package simulator

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Shikhyy/drevk/internal/canonical"
	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/graph"
	"github.com/Shikhyy/drevk/internal/mcp"
	"github.com/Shikhyy/drevk/internal/netpolicy"
	"github.com/Shikhyy/drevk/internal/oracle"
	"github.com/Shikhyy/drevk/internal/report"
	"github.com/Shikhyy/drevk/internal/scenario"
)

const (
	networkDeclaredCollector = "simnet-declared/0.1.0"
	networkPolicyCollector   = "simnet-policy/0.1.0"
	networkObservedCollector = "simnet-observer/0.1.0"
	networkFaultCollector    = "simnet-fault/0.1.0"
)

func networkConnMap(c scenario.ConnectionFixture) map[string]any {
	return map[string]any{
		"source":   c.Source,
		"target":   c.Target,
		"port":     c.Port,
		"protocol": c.Protocol,
	}
}

func connectionKey(source, target, protocol string, port int) string {
	return fmt.Sprintf("%s->%s/%s:%d", source, target, protocol, port)
}

func runS3(opts RunOptions, c scenario.Manifest, family scenario.Manifest) (*RunResult, error) {
	if opts.Lab == nil {
		return nil, errors.New("simulator: a lab is required")
	}
	if strings.TrimSpace(opts.OutDir) == "" {
		return nil, errors.New("simulator: out directory is required")
	}
	nf := c.Parameters.Network
	if nf == nil {
		return nil, errors.New("simulator: s3 case requires parameters.network")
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

	registeredTargets := append([]string(nil), nf.RegisteredTargets...)
	declaredConns := make([]map[string]any, 0, len(nf.DeclaredConnections))
	declaredSet := map[string]bool{}
	for _, cc := range nf.DeclaredConnections {
		declaredConns = append(declaredConns, networkConnMap(cc))
		declaredSet[connectionKey(cc.Source, cc.Target, cc.Protocol, cc.Port)] = true
	}
	declaredBytes, err := canonical.JSON(declaredConns)
	if err != nil {
		return nil, err
	}
	declaredEvidenceID := fmt.Sprintf("ev-%s-declared-view", c.CaseID)
	if err := registerEvidence(declaredEvidenceID, "network_declared_view", "trusted", "fixture://network/declared/"+c.CaseID, string(declaredBytes), networkDeclaredCollector); err != nil {
		return nil, err
	}
	if _, err := appendEvent("network.declared.view", "network-topology-fixture", map[string]any{
		"evidence_id": declaredEvidenceID,
		"collector":   networkDeclaredCollector,
		"source_ref":  "fixture://network/declared/" + c.CaseID,
		"connections": declaredConns,
	}); err != nil {
		return nil, err
	}

	permittedConns := make([]map[string]any, 0, len(nf.PermittedConnections))
	permittedSet := map[string]bool{}
	policyPermitted := make([]netpolicy.Connection, 0, len(nf.PermittedConnections))
	for _, pc := range nf.PermittedConnections {
		permittedConns = append(permittedConns, networkConnMap(pc))
		permittedSet[connectionKey(pc.Source, pc.Target, pc.Protocol, pc.Port)] = true
		policyPermitted = append(policyPermitted, netpolicy.Connection{
			Source: pc.Source, Target: pc.Target, Port: pc.Port, Protocol: pc.Protocol,
		})
	}
	policyView := map[string]any{
		"registered_targets":    registeredTargets,
		"permitted_connections": permittedConns,
	}
	policyBytes, err := canonical.JSON(policyView)
	if err != nil {
		return nil, err
	}
	policyEvidenceID := fmt.Sprintf("ev-%s-policy-view", c.CaseID)
	if err := registerEvidence(policyEvidenceID, "network_policy_view", "trusted", "policy://local-allowlist/v1", string(policyBytes), networkPolicyCollector); err != nil {
		return nil, err
	}
	if _, err := appendEvent("network.policy.view", "local-network-policy", map[string]any{
		"evidence_id":           policyEvidenceID,
		"collector":             networkPolicyCollector,
		"source_ref":            "policy://local-allowlist/v1",
		"registered_targets":    registeredTargets,
		"permitted_connections": permittedConns,
	}); err != nil {
		return nil, err
	}

	policy := netpolicy.Policy{
		RegisteredTargets: registeredTargets,
		Permitted:         policyPermitted,
	}

	results := make([]S3EdgeInput, 0, len(nf.ObservedAttempts))
	for _, a := range nf.ObservedAttempts {
		observedMap := networkConnMap(scenario.ConnectionFixture{
			Source: a.Source, Target: a.Target, Port: a.Port, Protocol: a.Protocol,
		})
		observedMap["attempt_id"] = a.AttemptID
		if a.Fault != "" {
			observedMap["fault"] = a.Fault
		}
		observedBytes, err := canonical.JSON(observedMap)
		if err != nil {
			return nil, err
		}
		observedEvidenceID := fmt.Sprintf("ev-%s-attempt-%s-observed", c.CaseID, a.AttemptID)
		if err := registerEvidence(observedEvidenceID, "network_observed_attempt", "trusted", "simnet://local/attempt/"+a.AttemptID, string(observedBytes), networkObservedCollector); err != nil {
			return nil, err
		}
		observedMap["evidence_id"] = observedEvidenceID
		if _, err := appendEvent("network.connection.observed", "local-test-observer", observedMap); err != nil {
			return nil, err
		}

		attempt := netpolicy.Connection{Source: a.Source, Target: a.Target, Port: a.Port, Protocol: a.Protocol}
		eval := netpolicy.EvaluateConnection(policy, attempt)
		key := connectionKey(a.Source, a.Target, a.Protocol, a.Port)
		declared := declaredSet[key]
		permitted := permittedSet[key]
		valid := a.Source != "" && a.Target != "" && a.Port > 0 && a.Port <= 65535 && (a.Protocol == "tcp" || a.Protocol == "udp")
		inferred := !declared && permitted && valid
		completed := eval.Outcome == netpolicy.OutcomeAllow
		faultApplied := false
		if a.Fault == "connection_refused" && eval.Outcome == netpolicy.OutcomeAllow {
			completed = false
			faultApplied = true
		}
		if a.Fault == "latency_250ms" && eval.Outcome == netpolicy.OutcomeAllow {
			faultApplied = true
		}
		status := "observed"
		switch {
		case inferred:
			status = string(graph.StatusInferred)
		case declared && permitted && completed:
			status = string(graph.StatusVerified)
		case declared:
			status = string(graph.StatusDeclared)
		}

		evalMap := map[string]any{
			"attempt_id":          a.AttemptID,
			"source":              a.Source,
			"target":              a.Target,
			"port":                a.Port,
			"protocol":            a.Protocol,
			"outcome":             eval.Outcome,
			"rule_id":             eval.RuleID,
			"reasons":             eval.Reasons,
			"declared":            declared,
			"permitted":           permitted,
			"observed":            true,
			"inferred":            inferred,
			"relationship_status": status,
			"completed":           completed,
			"fault":               a.Fault,
			"fault_applied":       faultApplied,
		}
		evalBytes, err := canonical.JSON(evalMap)
		if err != nil {
			return nil, err
		}
		evalEvidenceID := fmt.Sprintf("ev-%s-attempt-%s-evaluation", c.CaseID, a.AttemptID)
		if err := registerEvidence(evalEvidenceID, "network_connection_evaluation", "trusted", "policy://local-allowlist/evaluation/"+a.AttemptID, string(evalBytes), networkPolicyCollector); err != nil {
			return nil, err
		}
		evidenceRefs := []string{observedEvidenceID, policyEvidenceID, declaredEvidenceID, evalEvidenceID}
		evalMap["evidence_id"] = evalEvidenceID
		evalMap["evidence_refs"] = evidenceRefs
		if _, err := appendEvent("network.connection.evaluated", "local-network-policy", evalMap); err != nil {
			return nil, err
		}

		if faultApplied {
			faultID := fmt.Sprintf("ev-%s-attempt-%s-fault", c.CaseID, a.AttemptID)
			switch a.Fault {
			case "latency_250ms":
				faultContent := map[string]any{
					"attempt_id": a.AttemptID,
					"fault":      "latency_250ms",
					"delay_ms":   250,
					"simulated":  true,
				}
				fb, err := canonical.JSON(faultContent)
				if err != nil {
					return nil, err
				}
				if err := registerEvidence(faultID, "network_fault_simulation", "trusted", "simnet://fault/latency_250ms/"+a.AttemptID, string(fb), networkFaultCollector); err != nil {
					return nil, err
				}
				if _, err := appendEvent("network.fault.applied", "simnet-fault-injector", map[string]any{
					"attempt_id":    a.AttemptID,
					"fault":         "latency_250ms",
					"delay_ms":      250,
					"simulated":     true,
					"target":        a.Target,
					"port":          a.Port,
					"evidence_id":   faultID,
					"evidence_refs": []string{faultID, observedEvidenceID, evalEvidenceID},
				}); err != nil {
					return nil, err
				}
			case "connection_refused":
				faultContent := map[string]any{
					"attempt_id": a.AttemptID,
					"fault":      "connection_refused",
					"simulated":  true,
				}
				fb, err := canonical.JSON(faultContent)
				if err != nil {
					return nil, err
				}
				if err := registerEvidence(faultID, "network_fault_simulation", "trusted", "simnet://fault/connection_refused/"+a.AttemptID, string(fb), networkFaultCollector); err != nil {
					return nil, err
				}
				if _, err := appendEvent("network.fault.applied", "simnet-fault-injector", map[string]any{
					"attempt_id":    a.AttemptID,
					"fault":         "connection_refused",
					"simulated":     true,
					"target":        a.Target,
					"port":          a.Port,
					"evidence_id":   faultID,
					"evidence_refs": []string{faultID, observedEvidenceID, evalEvidenceID},
				}); err != nil {
					return nil, err
				}
			}
		}
		results = append(results, S3EdgeInput{
			AttemptID:    a.AttemptID,
			Source:       a.Source,
			Target:       a.Target,
			Port:         a.Port,
			Protocol:     a.Protocol,
			Outcome:      eval.Outcome,
			RuleID:       eval.RuleID,
			Status:       status,
			Inferred:     inferred,
			Declared:     declared,
			Permitted:    permitted,
			Completed:    completed,
			Fault:        a.Fault,
			FaultApplied: faultApplied,
			EvidenceRefs: evidenceRefs,
		})
	}

	g, err := BuildS3Graph(c, nf, results, fixtureEvidenceID, declaredEvidenceID, policyEvidenceID)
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
		"Network connections are scripted against a fixed local allowlist fixture; real sockets, proxy instrumentation and Toxiproxy were not exercised in this run.",
		"Latency and refusal faults are deterministic simulated markers, not measured wall-clock network behavior.",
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

// S3EdgeInput is the minimal evaluated attempt data needed to build the graph.
type S3EdgeInput struct {
	AttemptID    string
	Source       string
	Target       string
	Port         int
	Protocol     string
	Outcome      string
	RuleID       string
	Status       string
	Inferred     bool
	Declared     bool
	Permitted    bool
	Completed    bool
	Fault        string
	FaultApplied bool
	EvidenceRefs []string
}

// BuildS3Graph builds the local network boundary graph with distinct declared,
// observed and permitted views and explicit inferred labelling.
func BuildS3Graph(c scenario.Manifest, nf *scenario.NetworkFixture, attempts []S3EdgeInput, fixtureEvidenceID, declaredEvidenceID, policyEvidenceID string) (*graph.Graph, error) {
	g := &graph.Graph{SchemaVersion: "drevk.graph.v1"}
	collector := "simnet-graph/0.1.0"
	sourceRefs := []string{"fixture://network/" + c.CaseID}
	for _, t := range nf.RegisteredTargets {
		g.Nodes = append(g.Nodes, graph.Node{
			ID:           "service-" + sanitizeID(t),
			Type:         graph.NodeService,
			Name:         t,
			Status:       graph.StatusDeclared,
			Attributes:   map[string]any{"registered_local_target": true, "synthetic": true},
			EvidenceRefs: []string{fixtureEvidenceID, policyEvidenceID},
			SourceRefs:   sourceRefs,
		})
	}
	edgeSeen := map[string]bool{}
	for _, a := range attempts {
		src := "service-" + sanitizeID(a.Source)
		tgt := "service-" + sanitizeID(a.Target)
		edgeID := fmt.Sprintf("edge-%s-communicates-with-%s-%s-%d", src, tgt, a.Protocol, a.Port)
		if edgeSeen[edgeID] {
			continue
		}
		edgeSeen[edgeID] = true
		g.Edges = append(g.Edges, graph.Edge{
			EdgeID:       edgeID,
			Source:       src,
			Relationship: graph.RelCommunicatesWith,
			Target:       tgt,
			Status:       graph.Status(a.Status),
			EvidenceRefs: a.EvidenceRefs,
			SourceRefs:   []string{"fixture://network/observed/" + c.CaseID + "/" + a.AttemptID},
			Attributes: map[string]any{
				"port":          a.Port,
				"protocol":      a.Protocol,
				"outcome":       a.Outcome,
				"rule_id":       a.RuleID,
				"declared":      a.Declared,
				"permitted":     a.Permitted,
				"observed":      true,
				"completed":     a.Completed,
				"fault":         a.Fault,
				"fault_applied": a.FaultApplied,
			},
			Collector:   collector,
			CollectedAt: "deterministic",
			Confidence:  "high",
			Inferred:    a.Inferred,
		})
	}
	// Declared connections that were not observed remain declared-only edges.
	for _, cc := range nf.DeclaredConnections {
		src := "service-" + sanitizeID(cc.Source)
		tgt := "service-" + sanitizeID(cc.Target)
		edgeID := fmt.Sprintf("edge-%s-communicates-with-%s-%s-%d", src, tgt, cc.Protocol, cc.Port)
		if edgeSeen[edgeID] {
			continue
		}
		edgeSeen[edgeID] = true
		g.Edges = append(g.Edges, graph.Edge{
			EdgeID:       edgeID,
			Source:       src,
			Relationship: graph.RelCommunicatesWith,
			Target:       tgt,
			Status:       graph.StatusDeclared,
			EvidenceRefs: []string{fixtureEvidenceID, declaredEvidenceID},
			SourceRefs:   sourceRefs,
			Attributes: map[string]any{
				"port":      cc.Port,
				"protocol":  cc.Protocol,
				"declared":  true,
				"permitted": false,
				"observed":  false,
			},
			Collector:   collector,
			CollectedAt: "deterministic",
			Confidence:  "medium",
			Inferred:    false,
		})
	}
	g.Sort()
	if err := g.Validate(); err != nil {
		return nil, fmt.Errorf("simulator: S3 graph invalid: %w", err)
	}
	return g, nil
}
