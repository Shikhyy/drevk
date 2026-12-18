package policy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Plan is the typed DREVK incident-to-rehearsal output contract.
type Plan struct {
	SchemaVersion          string   `json:"schema_version"`
	Classification         string   `json:"classification"`
	Severity               string   `json:"severity"`
	AffectedAssets         []string `json:"affected_assets"`
	EvidenceRefs           []string `json:"evidence_refs"`
	FailurePath            []string `json:"failure_path"`
	TestPlan               TestPlan `json:"test_plan"`
	VerificationAssertions []string `json:"verification_assertions"`
	RollbackRequirements   []string `json:"rollback_requirements"`
	HumanApprovalRequired  bool     `json:"human_approval_required"`
	Uncertainty            []string `json:"uncertainty"`
}

// TestPlan is the proposed rehearsal environment and actions.
type TestPlan struct {
	Environment string     `json:"environment"`
	Tests       []PlanTest `json:"tests"`
}

// PlanTest is one allowlisted action and its expectation.
type PlanTest struct {
	Action       string   `json:"action"`
	Expected     string   `json:"expected"`
	TargetID     string   `json:"target_id,omitempty"`
	EvidenceRefs []string `json:"evidence_refs,omitempty"`
}

// PlanRefs is the evidence, graph and policy context a plan must stay within.
type PlanRefs struct {
	EvidenceIDs        map[string]bool
	NodeIDs            map[string]bool
	AllowedActions     map[string]bool
	PreApprovedActions map[string]bool
}

// AllowedActions is the fixed action allowlist from schemas/drevk-plan.schema.json.
var AllowedActions = map[string]bool{
	"VERIFY_SIGNATURE":                  true,
	"VERIFY_PROVENANCE":                 true,
	"CHECK_TOOL_SCHEMA_FINGERPRINT":     true,
	"INSPECT_ARGUMENT_PROVENANCE":       true,
	"CHECK_AUTHORIZATION_POLICY":        true,
	"INSPECT_DEPENDENCY_GRAPH":          true,
	"CHECK_EGRESS_POLICY":               true,
	"SIMULATE_LOCAL_DEPENDENCY_FAILURE": true,
	"VERIFY_BACKUP_RESTORE":             true,
	"VERIFY_RECOVERY_PATH":              true,
	"REQUEST_HUMAN_APPROVAL":            true,
	"ABSTAIN":                           true,
}

// StateChangingActions require human approval unless explicitly pre-approved
// by the scenario policy.
var StateChangingActions = map[string]bool{
	"SIMULATE_LOCAL_DEPENDENCY_FAILURE": true,
	"VERIFY_BACKUP_RESTORE":             true,
	"VERIFY_RECOVERY_PATH":              true,
}

// PlanValidator validates plan JSON against the versioned schema and the
// deterministic reference/policy rules.
type PlanValidator struct {
	schema *jsonschema.Schema
}

// NewPlanValidator compiles a JSON Schema document.
func NewPlanValidator(schemaName string, schemaJSON []byte) (*PlanValidator, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, fmt.Errorf("parse plan schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(schemaName, doc); err != nil {
		return nil, fmt.Errorf("add plan schema: %w", err)
	}
	sch, err := c.Compile(schemaName)
	if err != nil {
		return nil, fmt.Errorf("compile plan schema: %w", err)
	}
	return &PlanValidator{schema: sch}, nil
}

// NewPlanValidatorFromFile compiles the plan schema from a file path.
func NewPlanValidatorFromFile(path string) (*PlanValidator, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read plan schema: %w", err)
	}
	return NewPlanValidator("drevk-plan.schema.json", b)
}

// ValidateBytes validates raw plan JSON against the schema and then applies
// reference, action allowlist, approval and abstention rules.
func (v *PlanValidator) ValidateBytes(raw []byte, refs PlanRefs) (Plan, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return Plan{}, fmt.Errorf("plan is not valid JSON: %w", err)
	}
	if err := v.schema.Validate(doc); err != nil {
		return Plan{}, fmt.Errorf("plan schema validation failed: %w", err)
	}
	var plan Plan
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		return Plan{}, fmt.Errorf("decode plan: %w", err)
	}
	if err := ValidatePlanReferences(plan, refs); err != nil {
		return Plan{}, err
	}
	return plan, nil
}

// ValidatePlanReferences applies deterministic evidence, graph and action
// rules. It never trusts the model's own assertions about validity.
func ValidatePlanReferences(plan Plan, refs PlanRefs) error {
	var errs []string
	ensureRef := func(id, where string) {
		if refs.EvidenceIDs == nil || !refs.EvidenceIDs[id] {
			errs = append(errs, fmt.Sprintf("%s: evidence reference %q is not present in the supplied evidence package", where, id))
		}
	}
	for _, ref := range plan.EvidenceRefs {
		ensureRef(ref, "plan.evidence_refs")
	}
	if plan.Classification != "INSUFFICIENT_EVIDENCE" && len(plan.EvidenceRefs) == 0 {
		errs = append(errs, "plan.evidence_refs must reference at least one supplied evidence item for a non-abstention classification")
	}
	for _, asset := range plan.AffectedAssets {
		if refs.NodeIDs == nil || !refs.NodeIDs[asset] {
			errs = append(errs, fmt.Sprintf("affected asset %q is not present in the supplied graph slice", asset))
		}
	}
	if len(plan.TestPlan.Tests) == 0 {
		errs = append(errs, "plan.test_plan.tests must contain at least one allowlisted action")
	}
	if len(plan.TestPlan.Tests) > 0 {
		if plan.TestPlan.Environment != "isolated_sandbox" && plan.TestPlan.Environment != "local_fixture" {
			errs = append(errs, fmt.Sprintf("test environment %q is not allowed", plan.TestPlan.Environment))
		}
	}
	hasAbstain := false
	for i, test := range plan.TestPlan.Tests {
		where := fmt.Sprintf("plan.test_plan.tests[%d]", i)
		if !AllowedActions[test.Action] {
			errs = append(errs, fmt.Sprintf("%s: action %q is not in the fixed action allowlist", where, test.Action))
		}
		if len(refs.AllowedActions) > 0 && !refs.AllowedActions[test.Action] {
			errs = append(errs, fmt.Sprintf("%s: action %q is not allowed for this scenario", where, test.Action))
		}
		if test.Action == "ABSTAIN" {
			hasAbstain = true
		}
		if StateChangingActions[test.Action] {
			preApproved := refs.PreApprovedActions != nil && refs.PreApprovedActions[test.Action]
			if !plan.HumanApprovalRequired && !preApproved {
				errs = append(errs, fmt.Sprintf("%s: state-changing action %q requires human_approval_required=true or explicit pre-approval", where, test.Action))
			}
		}
		for _, ref := range test.EvidenceRefs {
			ensureRef(ref, where)
		}
		if test.TargetID != "" {
			if refs.NodeIDs == nil || !refs.NodeIDs[test.TargetID] {
				errs = append(errs, fmt.Sprintf("%s: target_id %q is not present in the supplied graph slice", where, test.TargetID))
			}
		}
	}
	if plan.Classification == "INSUFFICIENT_EVIDENCE" && !hasAbstain && len(plan.Uncertainty) == 0 {
		errs = append(errs, "INSUFFICIENT_EVIDENCE requires an ABSTAIN action or explicit uncertainty")
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		return fmt.Errorf("plan policy validation failed: %s", join(errs))
	}
	return nil
}

func join(s []string) string {
	var b bytes.Buffer
	for i, v := range s {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(v)
	}
	return b.String()
}

// ErrPlanInvalid is wrapped by plan validation failures.
var ErrPlanInvalid = errors.New("plan invalid")
