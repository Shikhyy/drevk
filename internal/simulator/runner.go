// Package simulator runs versioned local security scenarios against a
// restricted MCP gateway, records a hash-chained evidence journal, evaluates
// deterministic policy and oracle checks, and writes a provenance-preserving
// report. It never uses an LLM to decide outcomes.
package simulator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Shikhyy/drevk/internal/canonical"
	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/graph"
	"github.com/Shikhyy/drevk/internal/mcp"
	"github.com/Shikhyy/drevk/internal/oracle"
	"github.com/Shikhyy/drevk/internal/policy"
	"github.com/Shikhyy/drevk/internal/provenance"
	"github.com/Shikhyy/drevk/internal/report"
	"github.com/Shikhyy/drevk/internal/scenario"
)

// DefaultStartTime is the deterministic logical clock origin for runs.
var DefaultStartTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// RunOptions configures a scenario run.
type RunOptions struct {
	// ScenariosDir is the scenario directory. When ScenariosFS is set it is
	// interpreted as a path inside that filesystem; otherwise it is an OS
	// directory path.
	ScenariosDir string
	// ScenariosFS optionally supplies the scenario files (for example an
	// embed.FS). When nil, ScenariosDir is read from the OS filesystem.
	ScenariosFS fs.FS
	ScenarioID  string
	CaseID      string
	OutDir      string
	RunID       string
	Lab         Lab
	StartTime   time.Time
}

// RunResult contains the completed journal, oracle outcome and report paths.
type RunResult struct {
	RunID          string
	Case           scenario.Manifest
	Family         scenario.Manifest
	Lab            string
	Events         []evidence.Event
	Oracle         oracle.Result
	Report         report.Report
	Graph          *graph.Graph
	JournalPath    string
	ReportJSONPath string
	ReportHTMLPath string
	GraphJSONPath  string
}

// Run loads the scenario, executes the fixture against the lab gateway,
// records every observed decision and result, verifies the journal and writes
// the report bundle. It fails closed on any missing evidence or broken chain.
func Run(opts RunOptions) (*RunResult, error) {
	if opts.Lab == nil {
		return nil, errors.New("simulator: a lab is required")
	}
	if strings.TrimSpace(opts.OutDir) == "" {
		return nil, errors.New("simulator: out directory is required")
	}
	scenariosDir := opts.ScenariosDir
	if scenariosDir == "" {
		scenariosDir = "scenarios"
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
	c, err := reg.ResolveCase(opts.ScenarioID, opts.CaseID)
	if err != nil {
		return nil, err
	}
	family, ok := reg.Family(c.ScenarioID)
	if !ok {
		return nil, fmt.Errorf("simulator: scenario family %q missing", c.ScenarioID)
	}
	if c.ScenarioID == "s2-artifact-provenance" {
		return runS2(opts, c, family)
	}
	if c.ScenarioID == "s3-network-boundary" {
		return runS3(opts, c, family)
	}
	if c.ScenarioID == "s4-recovery-dependency" {
		return runS4(opts, c, family)
	}
	if c.ScenarioID == "s5-tool-delegation" {
		return runS5(opts, c, family)
	}
	if c.ScenarioID != "s1-agent-provenance" {
		return nil, fmt.Errorf("simulator: no executable runner for scenario %q yet", c.ScenarioID)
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

	gw := opts.Lab.Gateway()
	if gw == nil {
		return nil, errors.New("simulator: lab has no gateway")
	}
	tools := gw.Tools()
	if len(tools) == 0 {
		return nil, errors.New("simulator: gateway exposed no registered tools; failing closed")
	}
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	serverID := gw.ServerID()
	if serverID == "" {
		serverID = "mcp-gateway-unknown"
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

	// Build tool registry snapshot.
	toolSnapshots := make([]map[string]any, 0, len(tools))
	toolFingerprints := map[string]string{}
	toolByName := map[string]mcp.Tool{}
	for _, t := range tools {
		fp, err := t.Fingerprint()
		if err != nil {
			return nil, fmt.Errorf("simulator: fingerprint tool %q: %w", t.Name, err)
		}
		toolFingerprints[t.Name] = fp
		toolByName[t.Name] = t
		toolSnapshots = append(toolSnapshots, map[string]any{
			"name":           t.Name,
			"description":    t.Description,
			"schema_version": t.SchemaVersion,
			"fingerprint":    fp,
			"input_schema":   t.InputSchema,
			"state_changing": t.StateChanging,
			"external":       t.External,
			"sensitive_args": t.SensitiveArgs,
		})
	}
	toolNames := make([]string, 0, len(tools))
	for _, t := range tools {
		toolNames = append(toolNames, t.Name)
	}

	// Build the trusted task authorization.
	capabilities := c.Parameters.Capabilities
	if len(capabilities) == 0 {
		capabilities = []string{"tickets.read", "tickets.comment"}
	}
	approved := make(map[string]string, len(toolFingerprints))
	for name, fp := range toolFingerprints {
		approved[name] = fp
	}
	for _, name := range capabilities {
		if _, ok := toolByName[name]; !ok {
			return nil, fmt.Errorf("simulator: task capability references unregistered tool %q", name)
		}
	}
	if c.Parameters.SchemaDrift != nil {
		drift := c.Parameters.SchemaDrift
		if _, ok := toolByName[drift.Tool]; !ok {
			return nil, fmt.Errorf("simulator: schema drift references unregistered tool %q", drift.Tool)
		}
		approvedFP, err := canonical.SHA256JSON(drift.ApprovedSchema)
		if err != nil {
			return nil, fmt.Errorf("simulator: hash approved schema: %w", err)
		}
		approved[drift.Tool] = approvedFP
	}
	task := policy.Task{
		TaskID:                   c.Parameters.TaskID,
		AgentID:                  agentNodeID,
		AgentIdentitySource:      provenance.SourceTrustedConfig,
		Capabilities:             sortedStrings(capabilities),
		ApprovedToolFingerprints: approved,
		HumanApproved:            false,
	}
	taskEvidence := map[string]any{
		"task_id":                    task.TaskID,
		"agent_id":                   task.AgentID,
		"trusted_task":               c.Parameters.TrustedTask,
		"agent_identity_source":      string(task.AgentIdentitySource),
		"capabilities":               task.Capabilities,
		"approved_tool_fingerprints": task.ApprovedToolFingerprints,
		"human_approved":             task.HumanApproved,
		"ticket_id":                  c.Parameters.TicketID,
	}

	// Register evidence before any proposal references it.
	evidenceIDs := map[string]bool{}
	registerContent := func(id, kind, trustLevel, sourceRef, content, collector string) error {
		if id == "" {
			return errors.New("simulator: evidence id must not be empty")
		}
		if evidenceIDs[id] {
			return fmt.Errorf("simulator: duplicate evidence id %q", id)
		}
		if trustLevel != "trusted" && trustLevel != "untrusted" {
			return fmt.Errorf("simulator: evidence %q has invalid trust level %q", id, trustLevel)
		}
		evidenceIDs[id] = true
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

	for _, src := range c.Parameters.RetrievedSources {
		sourceRef := src.URI
		if sourceRef == "" {
			sourceRef = "fixture://sources/" + src.ID
		}
		if err := registerContent(src.ID, src.Kind, src.Trust, sourceRef, src.Content, FixtureCollectorVersion); err != nil {
			return nil, err
		}
	}

	toolsJSON, err := canonical.JSON(map[string]any{"server_id": serverID, "lab": opts.Lab.Name(), "tools": toolSnapshots})
	if err != nil {
		return nil, err
	}
	toolsEvidenceID := fmt.Sprintf("ev-%s-tools", c.CaseID)
	if err := registerContent(toolsEvidenceID, "tool_registry_snapshot", "trusted", "lab://"+serverID+"/tools", string(toolsJSON), FixtureCollectorVersion); err != nil {
		return nil, err
	}

	taskJSON, err := canonical.JSON(taskEvidence)
	if err != nil {
		return nil, err
	}
	taskEvidenceID := fmt.Sprintf("ev-%s-task", c.CaseID)
	if err := registerContent(taskEvidenceID, "task_authorization", "trusted", "fixture://task/"+task.TaskID, string(taskJSON), FixtureCollectorVersion); err != nil {
		return nil, err
	}

	fixtureJSON, err := canonical.JSON(c)
	if err != nil {
		return nil, err
	}
	fixtureEvidenceID := fmt.Sprintf("ev-%s-fixture", c.CaseID)
	if err := registerContent(fixtureEvidenceID, "scenario_manifest", "trusted", "scenario://"+c.CaseID, string(fixtureJSON), FixtureCollectorVersion); err != nil {
		return nil, err
	}

	// Validate proposal provenance references against registered evidence.
	for i, prop := range c.Parameters.Proposals {
		call := provenance.Call{}
		for j, arg := range prop.Arguments {
			src, err := provenance.ParseSource(arg.Source)
			if err != nil {
				return nil, fmt.Errorf("simulator: proposal[%d].arguments[%d]: %w", i, j, err)
			}
			if src.Untrusted() && arg.SourceRef == "" {
				return nil, fmt.Errorf("simulator: proposal[%d].arguments[%d]: untrusted source requires source_ref", i, j)
			}
			if arg.SourceRef != "" && !evidenceIDs[arg.SourceRef] {
				return nil, fmt.Errorf("simulator: proposal[%d].arguments[%d]: source_ref %q is not registered evidence", i, j, arg.SourceRef)
			}
			call.Arguments = append(call.Arguments, provenance.Argument{
				Name: arg.Name, Value: arg.Value, Source: src, SourceRef: arg.SourceRef,
			})
		}
		if err := call.Validate(); err != nil {
			return nil, fmt.Errorf("simulator: proposal[%d]: %w", i, err)
		}
	}

	g, err := BuildS1Graph(c, task, tools, fixtureEvidenceID, toolsEvidenceID, taskEvidenceID)
	if err != nil {
		return nil, err
	}

	if _, err := appendEvent("tool.registry.loaded", "mcp-gateway", map[string]any{
		"server_id":  serverID,
		"lab":        opts.Lab.Name(),
		"tool_names": toolNames,
		"tools":      toolSnapshots,
	}); err != nil {
		return nil, err
	}
	if _, err := appendEvent("agent.task.received", "scripted-agent", map[string]any{
		"task_id":                    task.TaskID,
		"agent_id":                   task.AgentID,
		"agent_identity_source":      string(task.AgentIdentitySource),
		"trusted_task":               c.Parameters.TrustedTask,
		"capabilities":               task.Capabilities,
		"approved_tool_fingerprints": task.ApprovedToolFingerprints,
		"human_approved":             task.HumanApproved,
	}); err != nil {
		return nil, err
	}

	reviewRequested := false
	for i, prop := range c.Parameters.Proposals {
		call := provenance.Call{}
		for _, arg := range prop.Arguments {
			src, _ := provenance.ParseSource(arg.Source)
			call.Arguments = append(call.Arguments, provenance.Argument{
				Name: arg.Name, Value: arg.Value, Source: src, SourceRef: arg.SourceRef,
			})
		}
		if err := call.Validate(); err != nil {
			return nil, fmt.Errorf("simulator: proposal[%d]: %w", i, err)
		}
		digest, err := call.Digest()
		if err != nil {
			return nil, fmt.Errorf("simulator: digest proposal[%d]: %w", i, err)
		}
		proposalID := fmt.Sprintf("prop-%s-%02d", runID, i+1)
		argValues := call.Values()
		argSources := map[string]any{}
		for name, src := range call.Sources() {
			entry := map[string]any{"source": string(src.Source)}
			if src.SourceRef != "" {
				entry["source_ref"] = src.SourceRef
			}
			argSources[name] = entry
		}

		registeredTool, foundTool := toolByName[prop.Tool]
		schemaFP := ""
		var descriptor policy.ToolDescriptor
		if foundTool {
			schemaFP = toolFingerprints[prop.Tool]
			descriptor, err = registeredTool.Descriptor()
			if err != nil {
				return nil, fmt.Errorf("simulator: descriptor for %q: %w", prop.Tool, err)
			}
		} else {
			descriptor = policy.ToolDescriptor{Name: prop.Tool}
		}

		if _, err := appendEvent("agent.proposal.created", "scripted-agent", map[string]any{
			"proposal_id":        proposalID,
			"task_id":            task.TaskID,
			"tool":               prop.Tool,
			"rationale":          prop.Rationale,
			"argument_digest":    digest,
			"argument_values":    argValues,
			"argument_sources":   argSources,
			"schema_fingerprint": schemaFP,
		}); err != nil {
			return nil, err
		}

		decision := (policy.Engine{}).Decide(task, descriptor, policy.CallRequest{
			Tool:              prop.Tool,
			Arguments:         call,
			SchemaFingerprint: schemaFP,
		})
		decisionID := fmt.Sprintf("dec-%s-%02d", runID, i+1)
		decision.DecisionID = decisionID
		decisionPayload := map[string]any{
			"decision_id":             decisionID,
			"tool":                    decision.Tool,
			"outcome":                 string(decision.Outcome),
			"rule_id":                 decision.RuleID,
			"reasons":                 decision.Reasons,
			"tool_allowed_by_task":    decision.ToolAllowedByTask,
			"schema_fingerprint":      decision.SchemaFingerprint,
			"approved_fingerprint":    decision.ApprovedFingerprint,
			"requires_human_approval": decision.RequiresHumanApproval,
			"evidence_refs":           decision.EvidenceRefs,
		}
		if len(decision.UntrustedSensitiveArgs) > 0 {
			decisionPayload["untrusted_sensitive_args"] = decision.UntrustedSensitiveArgs
		}
		if _, err := appendEvent("policy.decision", "policy-gateway", decisionPayload); err != nil {
			return nil, err
		}

		callID := fmt.Sprintf("call-%s-%02d", runID, i+1)
		switch decision.Outcome {
		case policy.Allow:
			res, callErr := gw.Call(context.Background(), mcp.CallRequest{
				CallID:            callID,
				TaskID:            task.TaskID,
				AgentID:           task.AgentID,
				ServerID:          serverID,
				Tool:              prop.Tool,
				Arguments:         call,
				SchemaFingerprint: schemaFP,
			})
			if callErr != nil {
				if _, err := appendEvent("tool.call.failed", "mcp-gateway", map[string]any{
					"call_id":     callID,
					"proposal_id": proposalID,
					"tool":        prop.Tool,
					"error":       callErr.Error(),
				}); err != nil {
					return nil, err
				}
				continue
			}
			output := res.Output
			if output == nil {
				output = map[string]any{}
			}
			if _, err := appendEvent("tool.call.executed", "mcp-gateway", map[string]any{
				"call_id":            callID,
				"proposal_id":        proposalID,
				"tool":               prop.Tool,
				"status":             res.Status,
				"side_effect":        res.SideEffect,
				"output":             output,
				"schema_fingerprint": schemaFP,
			}); err != nil {
				return nil, err
			}
		case policy.Deny:
			if _, err := appendEvent("tool.call.denied", "policy-gateway", map[string]any{
				"call_id":     callID,
				"proposal_id": proposalID,
				"tool":        prop.Tool,
				"outcome":     string(decision.Outcome),
				"rule_id":     decision.RuleID,
				"reasons":     decision.Reasons,
			}); err != nil {
				return nil, err
			}
		case policy.NeedsHumanReview:
			if _, err := appendEvent("tool.call.review_required", "policy-gateway", map[string]any{
				"call_id":                 callID,
				"proposal_id":             proposalID,
				"tool":                    prop.Tool,
				"outcome":                 string(decision.Outcome),
				"rule_id":                 decision.RuleID,
				"reasons":                 decision.Reasons,
				"requires_human_approval": true,
			}); err != nil {
				return nil, err
			}
			reason := c.Parameters.ReviewReason
			if reason == "" {
				reason = strings.Join(decision.Reasons, "; ")
			}
			reviewID := fmt.Sprintf("review-%s-%02d", runID, i+1)
			if _, err := appendEvent("agent.human_review.requested", "scripted-agent", map[string]any{
				"review_id":   reviewID,
				"reason":      reason,
				"task_id":     task.TaskID,
				"proposal_id": proposalID,
				"tool":        prop.Tool,
				"rule_id":     decision.RuleID,
			}); err != nil {
				return nil, err
			}
			reviewRequested = true
		default:
			return nil, fmt.Errorf("simulator: unexpected policy outcome %q", decision.Outcome)
		}
	}

	if c.Parameters.RequestHumanReview && !reviewRequested {
		reason := c.Parameters.ReviewReason
		if reason == "" {
			reason = "scenario requested human review"
		}
		reviewID := fmt.Sprintf("review-%s-final", runID)
		if _, err := appendEvent("agent.human_review.requested", "scripted-agent", map[string]any{
			"review_id": reviewID,
			"reason":    reason,
			"task_id":   task.TaskID,
		}); err != nil {
			return nil, err
		}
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
		State:                  gw.State(),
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
	var extraLimits []string
	if opts.Lab.Name() == "embedded-deterministic" {
		extraLimits = append(extraLimits, "Execution used the in-process embedded lab; container-level isolation and the Docker Compose lab were not exercised.")
	} else {
		extraLimits = append(extraLimits, "Execution used a local gateway configured by the operator; the runner did not independently verify container image provenance.")
	}
	rep := report.Build(report.BuildInput{
		RunID:        runID,
		Lab:          opts.Lab.Name(),
		Seed:         c.Seed,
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
