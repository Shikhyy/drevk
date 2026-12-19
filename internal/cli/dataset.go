package cli

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"

	drevkassets "github.com/Shikhyy/drevk"
	"github.com/Shikhyy/drevk/internal/dataset"
)

// defaultPlanSchemaPath is the path to schemas/drevk-plan.schema.json used
// when the CLI is run from the repository root.
const defaultPlanSchemaPath = "schemas/drevk-plan.schema.json"

// defaultRecordSchemaPath is the path to schemas/training-record.schema.json
// used when the CLI is run from the repository root.
const defaultRecordSchemaPath = "schemas/training-record.schema.json"

func runDataset(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: drevk dataset <generate|validate> [flags]")
		return 2
	}
	switch args[0] {
	case "generate":
		return runDatasetGenerate(args[1:], stdout, stderr)
	case "validate":
		return runDatasetValidate(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown dataset subcommand %q\n\n", args[0])
		fmt.Fprintln(stderr, "usage: drevk dataset <generate|validate> [flags]")
		return 2
	}
}

func runDatasetGenerate(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("dataset generate", stderr)
	scenariosDir := fs.String("scenarios", "", "scenario manifest directory (default: ./scenarios if present, else embedded fixtures)")
	outDir := fs.String("out", "datasets/generated", "output directory for the generated dataset")
	version := fs.String("version", "", "dataset version (default 0.1.0-simulator)")
	startTime := fs.String("start-time", "", "RFC3339 logical clock start (default 2026-01-01T00:00:00Z)")
	if code, ok := parseFlags(fs, args); !ok {
		return code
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
	scenFS, scenRoot, err := resolveScenarioSource(*scenariosDir)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	opts := dataset.GenerateOptions{
		ScenariosDir:   scenRoot,
		ScenariosFS:    scenFS,
		OutDir:         *outDir,
		DatasetVersion: *version,
		StartTime:      start,
	}
	m, err := dataset.Generate(opts)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "dataset %s generated: rows=%d train=%d validation=%d test=%d rejected=%d\n",
		m.DatasetName, m.RowCount, m.SplitCounts["train"], m.SplitCounts["validation"], m.SplitCounts["test"], m.RejectedCount)
	fmt.Fprintf(stdout, "sealed test cases: %s\n", strings.Join(m.SealedTestCases, ","))
	for _, c := range m.RejectedCases {
		fmt.Fprintf(stdout, "  rejected (%s): %s\n", c.RejectionReason, c.CaseID)
	}
	fmt.Fprintf(stdout, "written to %s\n", *outDir)
	return 0
}

// resolveSchemaSource picks where the plan/record JSON schemas are read
// from. Explicitly passed paths are always honoured as OS paths. Otherwise a
// ./schemas directory in the working directory wins (repository checkout);
// failing that the schemas embedded in the binary are used, so
// `drevk dataset validate` also works from an installed binary.
func resolveSchemaSource(planFlag, recordFlag string) (planPath, recordPath string, schemasFS fs.FS, err error) {
	if planFlag != "" || recordFlag != "" {
		planPath, recordPath = planFlag, recordFlag
		if planPath == "" {
			planPath = defaultPlanSchemaPath
		}
		if recordPath == "" {
			recordPath = defaultRecordSchemaPath
		}
		return planPath, recordPath, nil, nil
	}
	if info, statErr := os.Stat("schemas"); statErr == nil && info.IsDir() {
		return defaultPlanSchemaPath, defaultRecordSchemaPath, nil, nil
	}
	return "schemas/drevk-plan.schema.json", "schemas/training-record.schema.json", drevkassets.Schemas, nil
}

func runDatasetValidate(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("dataset validate", stderr)
	dir := fs.String("dir", "datasets/generated", "dataset directory")
	planSchemaPath := fs.String("plan-schema", "", "path to drevk-plan.schema.json (default: ./schemas if present, else embedded)")
	recordSchemaPath := fs.String("record-schema", "", "path to training-record.schema.json (default: ./schemas if present, else embedded)")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	planPath, recordPath, schemasFS, err := resolveSchemaSource(*planSchemaPath, *recordSchemaPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	report, err := dataset.ValidateDir(dataset.ValidateOptions{
		Dir:              *dir,
		PlanSchemaPath:   planPath,
		RecordSchemaPath: recordPath,
		SchemasFS:        schemasFS,
	})
	if err != nil {
		if ve, ok := err.(*dataset.ValidationError); ok {
			for _, issue := range ve.Issues {
				fmt.Fprintf(stderr, "issue: %s\n", issue)
			}
			fmt.Fprintf(stderr, "dataset validation failed with %d issue(s)\n", len(ve.Issues))
			return 1
		}
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	if !report.Valid {
		for _, issue := range report.Issues {
			fmt.Fprintf(stderr, "issue: %s\n", issue)
		}
		fmt.Fprintf(stderr, "dataset validation failed\n")
		return 1
	}
	fmt.Fprintf(stdout, "dataset valid: rows=%d train=%d validation=%d test=%d rejected=%d\n",
		report.RowCount, report.SplitCounts["train"], report.SplitCounts["validation"], report.SplitCounts["test"], report.RejectedCount)
	fmt.Fprintf(stdout, "diagnostic contract: %s diagnostic_validation={%s}\n",
		report.DiagnosticContractVersion, formatCounts(report.DiagnosticValidationCounts))
	fmt.Fprintf(stdout, "families: %s\n", formatCounts(report.FamilyCounts))
	fmt.Fprintf(stdout, "classifications: %s\n", formatCounts(report.ClassificationCounts))
	fmt.Fprintf(stdout, "expected outcomes: %s\n", formatCounts(report.ExpectedOutcomeCounts))
	fmt.Fprintf(stdout, "observed outcomes: %s\n", formatCounts(report.ObservedOutcomeCounts))
	fmt.Fprintf(stdout, "duplicate checks: %d\n", report.DuplicateChecks)
	fmt.Fprintf(stdout, "evidence-ref checks: checks=%d failures=%d\n", report.EvidenceRefChecks, report.EvidenceRefFailures)
	fmt.Fprintf(stdout, "leakage audit: passed=%v checked_rows=%d\n",
		report.LeakageAudit.Passed, report.LeakageAudit.CheckedRows)
	fmt.Fprintln(stdout, "manifest hashes:")
	hashNames := make([]string, 0, len(report.FileHashes))
	for name := range report.FileHashes {
		hashNames = append(hashNames, name)
	}
	sort.Strings(hashNames)
	for _, name := range hashNames {
		fmt.Fprintf(stdout, "  %s sha256:%s\n", name, report.FileHashes[name])
	}
	return 0
}

func formatCounts(counts map[string]int) string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, counts[k]))
	}
	return strings.Join(parts, ",")
}
