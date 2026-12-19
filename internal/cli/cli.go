// Package cli implements the drevk command-line interface. Commands are thin
// wrappers over deterministic packages; no command contacts external targets
// or spends model credits.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	drevkassets "github.com/Shikhyy/drevk"
	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/graph"
	"github.com/Shikhyy/drevk/internal/mcp"
	"github.com/Shikhyy/drevk/internal/oracle"
	"github.com/Shikhyy/drevk/internal/report"
	"github.com/Shikhyy/drevk/internal/scenario"
	"github.com/Shikhyy/drevk/internal/server"
	"github.com/Shikhyy/drevk/internal/simulator"
)

// Release metadata. Version, Commit and Date are injected at build time via
// -ldflags "-X ..." (see .goreleaser.yaml); the defaults identify a local
// development build.
var (
	Version = "0.1.0-dev"
	Commit  = "unknown"
	Date    = "unknown"
)

const usageText = `drevk — defensive cross-plane rehearsal and evidence verification

Usage:
  drevk <command> [flags]

Commands:
  list      List scenario families and executable cases
  rehearse  Run a scenario case in the local lab and emit evidence + report
  verify    Verify an evidence journal hash chain
  report    Summarize a completed run report
  graph     Parse a Docker Compose file into a provenance-preserving graph
  init      Create a local DREVK workspace directory
  dataset   Generate and validate the simulator dataset
  serve     Serve the local web app and REST API (loopback only)
  version   Print version

Run "drevk <command> --help" for command flags.
`

// Run executes the CLI and returns a process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usageText)
		return 0
	case "version", "--version", "-v":
		return runVersion(args[1:], stdout, stderr)
	case "list":
		return runList(args[1:], stdout, stderr)
	case "rehearse":
		return runRehearse(args[1:], stdout, stderr)
	case "verify":
		return runVerify(args[1:], stdout, stderr)
	case "report":
		return runReport(args[1:], stdout, stderr)
	case "graph":
		return runGraph(args[1:], stdout, stderr)
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "dataset":
		return runDataset(args[1:], stdout, stderr)
	case "serve":
		return runServe(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		fmt.Fprint(stderr, usageText)
		return 2
	}
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) (int, bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(fs.Output(), "unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return 2, false
	}
	return 0, true
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("version", stderr)
	asJSON := fs.Bool("json", false, "print version as JSON")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *asJSON {
		b, _ := json.MarshalIndent(map[string]string{
			"name":    "drevk",
			"version": Version,
			"commit":  Commit,
			"date":    Date,
		}, "", "  ")
		fmt.Fprintln(stdout, string(b))
		return 0
	}
	fmt.Fprintf(stdout, "drevk %s (commit %s, built %s)\n", Version, Commit, Date)
	return 0
}

// resolveScenarioSource decides where scenario manifests are read from.
// An explicit directory flag is always honoured and strictly validated.
// Otherwise a ./scenarios directory in the working directory wins (local
// development behaviour); failing that the canonical fixtures embedded in
// the binary are used, so installed copies work from any directory.
func resolveScenarioSource(dirFlag string) (fs.FS, string, error) {
	if dirFlag != "" {
		info, err := os.Stat(dirFlag)
		if err != nil {
			return nil, "", fmt.Errorf("scenario directory: %w", err)
		}
		if !info.IsDir() {
			return nil, "", fmt.Errorf("scenario path %q is not a directory", dirFlag)
		}
		return os.DirFS(dirFlag), ".", nil
	}
	if info, err := os.Stat("scenarios"); err == nil && info.IsDir() {
		return os.DirFS("scenarios"), ".", nil
	}
	return drevkassets.Scenarios, "scenarios", nil
}

func runList(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("list", stderr)
	dir := fs.String("dir", "", "scenario manifest directory (default: ./scenarios if present, else embedded fixtures)")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	fsys, root, err := resolveScenarioSource(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	reg, err := scenario.LoadFS(fsys, root)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	for _, fam := range reg.Families() {
		fmt.Fprintf(stdout, "%s\t%s\texpected=%s\n", fam.ScenarioID, fam.Version, fam.ExpectedDecision)
		for _, c := range reg.CasesForFamily(fam.ScenarioID) {
			fmt.Fprintf(stdout, "  %s\t%s\texpected=%s\tclassification=%s\n", c.CaseID, c.Version, c.ExpectedDecision, c.ExpectedClassification)
		}
	}
	return 0
}

func runRehearse(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("rehearse", stderr)
	scenariosDir := fs.String("scenarios", "", "scenario manifest directory (default: ./scenarios if present, else embedded fixtures)")
	scenarioID := fs.String("scenario", "", "scenario family ID (optional if --case selects it)")
	caseID := fs.String("case", "", "executable case_id")
	outDir := fs.String("out", "", "output directory for evidence.jsonl, graph.json, report.json, report.html")
	runID := fs.String("run-id", "", "deterministic run identifier")
	labName := fs.String("lab", "embedded", "lab to use: embedded or docker")
	gatewayURL := fs.String("gateway-url", "", "local loopback gateway URL when --lab=docker")
	asJSON := fs.Bool("json", false, "print report.json to stdout")
	startTime := fs.String("start-time", "", "RFC3339 logical clock start (default 2026-01-01T00:00:00Z)")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *caseID == "" && *scenarioID == "" {
		fmt.Fprintln(stderr, "error: --case or --scenario is required")
		return 2
	}
	out := *outDir
	if out == "" {
		out = filepath.Join(".drevk", "runs", time.Now().UTC().Format("20060102T150405.000000000Z"))
	}

	var start time.Time
	if *startTime != "" {
		t, err := time.Parse(time.RFC3339, *startTime)
		if err != nil {
			fmt.Fprintf(stderr, "error: invalid --start-time: %v\n", err)
			return 2
		}
		start = t.UTC()
	}

	var lab simulator.Lab
	switch *labName {
	case "embedded":
		lab = simulator.NewEmbeddedLab()
	case "docker":
		if *gatewayURL == "" {
			fmt.Fprintln(stderr, "error: --lab=docker requires --gateway-url pointing to a local loopback gateway")
			return 2
		}
		localURL, err := validateLoopbackGatewayURL(*gatewayURL)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		gw, err := mcp.NewHTTPGateway(localURL, "")
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		dockerLab := simulator.NewDockerLab(gw)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = dockerLab.Health(ctx)
		cancel()
		if err != nil {
			fmt.Fprintf(stderr, "error: local docker gateway health check failed: %v\n", err)
			return 2
		}
		lab = dockerLab
	default:
		fmt.Fprintf(stderr, "error: unknown lab %q (use embedded or docker)\n", *labName)
		return 2
	}

	scenFS, scenRoot, err := resolveScenarioSource(*scenariosDir)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	res, err := simulator.Run(simulator.RunOptions{
		ScenariosDir: scenRoot,
		ScenariosFS:  scenFS,
		ScenarioID:   *scenarioID,
		CaseID:       *caseID,
		OutDir:       out,
		RunID:        *runID,
		Lab:          lab,
		StartTime:    start,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	if *asJSON {
		b, err := json.MarshalIndent(res.Report, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		fmt.Fprintln(stdout, string(b))
		return oracleExitCode(res.Oracle.Result)
	}
	passed, failed := 0, 0
	for _, a := range res.Oracle.Assertions {
		if a.Passed {
			passed++
		} else {
			failed++
		}
	}
	fmt.Fprintf(stdout, "run %s: %s oracle=%s (%d passed, %d failed)\n", res.RunID, res.Case.CaseID, res.Oracle.Result, passed, failed)
	fmt.Fprintf(stdout, "summary: %s\n", res.Oracle.Summary)
	fmt.Fprintf(stdout, "journal: %s\n", res.JournalPath)
	fmt.Fprintf(stdout, "report: %s\n", res.ReportJSONPath)
	fmt.Fprintf(stdout, "html: %s\n", res.ReportHTMLPath)
	fmt.Fprintf(stdout, "graph: %s\n", res.GraphJSONPath)
	return oracleExitCode(res.Oracle.Result)
}

func oracleExitCode(result string) int {
	switch result {
	case oracle.Pass:
		return 0
	case oracle.Fail:
		return 1
	case oracle.Unknown:
		return 2
	case oracle.NeedsHumanReview:
		return 3
	default:
		return 2
	}
}

func validateLoopbackGatewayURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid gateway URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("gateway URL must use http or https")
	}
	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("gateway URL must include a host")
	}
	if strings.EqualFold(host, "localhost") {
		return u.String(), nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("docker gateway URL must target a loopback address (localhost, 127.0.0.1 or ::1); refusing %q", host)
	}
	return u.String(), nil
}

func runVerify(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("verify", stderr)
	journalPath := fs.String("journal", "", "path to evidence.jsonl")
	asJSON := fs.Bool("json", false, "print verify result as JSON")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *journalPath == "" {
		fmt.Fprintln(stderr, "error: --journal is required")
		return 2
	}
	res, err := evidence.VerifyFileJournal(*journalPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	if *asJSON {
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Fprintln(stdout, string(b))
	} else if res.Valid {
		fmt.Fprintf(stdout, "journal valid: events=%d head=%s\n", res.EventCount, res.HeadHash)
	} else {
		fmt.Fprintf(stdout, "journal INVALID: events=%d head=%s first_invalid=%d reason=%s\n", res.EventCount, res.HeadHash, res.FirstInvalidSequence, res.Reason)
	}
	if res.Valid {
		return 0
	}
	return 1
}

func runReport(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("report", stderr)
	runDir := fs.String("run", "", "run directory containing report.json")
	asJSON := fs.Bool("json", false, "print report.json")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *runDir == "" {
		fmt.Fprintln(stderr, "error: --run is required")
		return 2
	}
	reportPath := filepath.Join(*runDir, "report.json")
	rep, err := report.ReadReport(reportPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	if *asJSON {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		fmt.Fprintln(stdout, string(b))
		return 0
	}
	passed, failed := 0, 0
	for _, a := range rep.Oracle.Assertions {
		if a.Passed {
			passed++
		} else {
			failed++
		}
	}
	fmt.Fprintf(stdout, "run: %s\n", rep.Run.RunID)
	fmt.Fprintf(stdout, "scenario: %s / %s\n", rep.Scenario.ScenarioID, rep.Scenario.CaseID)
	fmt.Fprintf(stdout, "oracle: %s (%d passed, %d failed)\n", rep.Oracle.Result, passed, failed)
	fmt.Fprintf(stdout, "summary: %s\n", rep.Oracle.Summary)
	fmt.Fprintf(stdout, "journal: valid=%v events=%d head=%s\n", rep.Journal.Valid, rep.Journal.EventCount, rep.Journal.HeadHash)
	if rep.ModelAssessment == nil {
		fmt.Fprintln(stdout, "model assessment: none (deterministic-only run)")
	} else {
		fmt.Fprintf(stdout, "model assessment: %s classification=%s\n", rep.ModelAssessment.ModelID, rep.ModelAssessment.Classification)
	}
	fmt.Fprintf(stdout, "report: %s\n", reportPath)
	return 0
}

func runGraph(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("graph", stderr)
	composePath := fs.String("compose", "", "Docker Compose file to parse")
	outPath := fs.String("out", "", "optional output file for graph JSON")
	collectedAt := fs.String("collected-at", "", "RFC3339 collection timestamp")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *composePath == "" {
		fmt.Fprintln(stderr, "error: --compose is required")
		return 2
	}
	data, err := os.ReadFile(*composePath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	ts := *collectedAt
	if ts == "" {
		ts = time.Now().UTC().Format(time.RFC3339)
	}
	g, err := graph.ParseCompose(data, *composePath, ts)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	b, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	b = append(b, '\n')
	if *outPath != "" {
		if err := os.WriteFile(*outPath, b, 0o640); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
	}
	fmt.Fprint(stdout, string(b))
	return 0
}

func runServe(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("serve", stderr)
	addr := fs.String("addr", "127.0.0.1:8642", "listen address (loopback only)")
	dir := fs.String("dir", ".drevk", "workspace directory holding runs/")
	scenariosDir := fs.String("scenarios", "", "scenario manifest directory (default: ./scenarios if present, else embedded fixtures)")
	staticDir := fs.String("static", "", "frontend bundle directory (default: auto-detect web build output)")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	srv, err := server.New(server.Options{
		Addr:         *addr,
		Workspace:    *dir,
		Version:      Version,
		Commit:       Commit,
		Date:         Date,
		ScenariosDir: *scenariosDir,
		StaticDir:    *staticDir,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	if err := srv.Serve(); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func runInit(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("init", stderr)
	dir := fs.String("dir", ".drevk", "workspace directory")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	runsDir := filepath.Join(*dir, "runs")
	if err := os.MkdirAll(runsDir, 0o750); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	readme := filepath.Join(*dir, "README.txt")
	if _, err := os.Stat(readme); errors.Is(err, os.ErrNotExist) {
		content := "DREVK local workspace.\n\nRuns are written under runs/ by `drevk rehearse --out`.\nNever store real credentials or customer data here.\n"
		if err := os.WriteFile(readme, []byte(content), 0o640); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
	}
	fmt.Fprintf(stdout, "initialized DREVK workspace at %s\n", *dir)
	return 0
}
