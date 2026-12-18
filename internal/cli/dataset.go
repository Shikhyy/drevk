package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/drevk/drevk/internal/dataset"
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
	scenariosDir := fs.String("scenarios", "scenarios", "scenario manifest directory")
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
	opts := dataset.GenerateOptions{
		ScenariosDir:   *scenariosDir,
		OutDir:         *outDir,
		DatasetVersion: *version,
		StartTime:      start,
	}
	m, err := dataset.Generate(opts)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "dataset %s generated: rows=%d train=%d validation=%d test=%d skipped=%d\n",
		m.DatasetName, m.RowCount, m.SplitCounts["train"], m.SplitCounts["validation"], m.SplitCounts["test"], len(m.SkippedCases))
	for _, c := range m.SkippedCases {
		fmt.Fprintf(stdout, "  skipped (oracle FAIL): %s\n", c)
	}
	fmt.Fprintf(stdout, "written to %s\n", *outDir)
	return 0
}

func runDatasetValidate(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("dataset validate", stderr)
	dir := fs.String("dir", "datasets/generated", "dataset directory")
	planSchemaPath := fs.String("plan-schema", defaultPlanSchemaPath, "path to drevk-plan.schema.json")
	recordSchemaPath := fs.String("record-schema", defaultRecordSchemaPath, "path to training-record.schema.json")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	report, err := dataset.ValidateDir(dataset.ValidateOptions{
		Dir:              *dir,
		PlanSchemaPath:   *planSchemaPath,
		RecordSchemaPath: *recordSchemaPath,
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
	fmt.Fprintf(stdout, "dataset valid: rows=%d train=%d validation=%d test=%d\n",
		report.RowCount, report.SplitCounts["train"], report.SplitCounts["validation"], report.SplitCounts["test"])
	fmt.Fprintf(stdout, "leakage audit: passed=%v checked_rows=%d\n",
		report.LeakageAudit.Passed, report.LeakageAudit.CheckedRows)
	return 0
}
