package scenario

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Registry holds loaded scenario families and executable cases.
type Registry struct {
	families map[string]Manifest
	cases    map[string]Manifest
}

// LoadDir walks dir for YAML manifests. A manifest with case_id is a case;
// otherwise it is a scenario family.
func LoadDir(dir string) (*Registry, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("scenario directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("scenario path %q is not a directory", dir)
	}
	return LoadFS(os.DirFS(dir), ".")
}

// LoadFS walks root inside fsys for YAML manifests using the same rules as
// LoadDir. It allows callers to load scenarios from an embed.FS or any other
// filesystem abstraction.
func LoadFS(fsys fs.FS, root string) (*Registry, error) {
	info, err := fs.Stat(fsys, root)
	if err != nil {
		return nil, fmt.Errorf("scenario directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("scenario path %q is not a directory", root)
	}
	reg := &Registry{families: map[string]Manifest{}, cases: map[string]Manifest{}}
	var files []string
	err = fs.WalkDir(fsys, root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if i := strings.LastIndexByte(path, '.'); i >= 0 {
			ext := strings.ToLower(path[i:])
			if ext == ".yaml" || ext == ".yml" {
				files = append(files, path)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, path := range files {
		b, err := fs.ReadFile(fsys, path)
		if err != nil {
			return nil, fmt.Errorf("read manifest %s: %w", path, err)
		}
		m, err := parseManifest(path, b)
		if err != nil {
			return nil, err
		}
		if m.CaseID == "" {
			if err := m.ValidateFamily(); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			if _, exists := reg.families[m.ScenarioID]; exists {
				return nil, fmt.Errorf("%s: duplicate scenario family %q", path, m.ScenarioID)
			}
			reg.families[m.ScenarioID] = m
		} else {
			if err := m.ValidateCase(); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			if _, exists := reg.cases[m.CaseID]; exists {
				return nil, fmt.Errorf("%s: duplicate case_id %q", path, m.CaseID)
			}
			reg.cases[m.CaseID] = m
		}
	}
	for id, c := range reg.cases {
		if _, ok := reg.families[c.ScenarioID]; !ok {
			return nil, fmt.Errorf("case %q references unknown scenario family %q", id, c.ScenarioID)
		}
	}
	return reg, nil
}

// LoadFile parses one YAML manifest.
func LoadFile(path string) (Manifest, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	return parseManifest(path, b)
}

func parseManifest(path string, b []byte) (Manifest, error) {
	var m Manifest
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("%s: parse manifest: %w", path, err)
	}
	return m, nil
}

// Families returns scenario family manifests sorted by scenario_id.
func (r *Registry) Families() []Manifest {
	out := make([]Manifest, 0, len(r.families))
	for _, m := range r.families {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ScenarioID < out[j].ScenarioID })
	return out
}

// Cases returns executable cases sorted by case_id.
func (r *Registry) Cases() []Manifest {
	out := make([]Manifest, 0, len(r.cases))
	for _, m := range r.cases {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CaseID < out[j].CaseID })
	return out
}

// Family returns a scenario family by ID.
func (r *Registry) Family(id string) (Manifest, bool) {
	m, ok := r.families[id]
	return m, ok
}

// Case returns an executable case by case_id.
func (r *Registry) Case(id string) (Manifest, bool) {
	m, ok := r.cases[id]
	return m, ok
}

// CasesForFamily returns executable cases for a scenario family sorted by case_id.
func (r *Registry) CasesForFamily(scenarioID string) []Manifest {
	var out []Manifest
	for _, m := range r.cases {
		if m.ScenarioID == scenarioID {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CaseID < out[j].CaseID })
	return out
}

// ResolveCase selects a single case, optionally checking the scenario family.
func (r *Registry) ResolveCase(scenarioID, caseID string) (Manifest, error) {
	if caseID != "" {
		m, ok := r.Case(caseID)
		if !ok {
			return Manifest{}, fmt.Errorf("unknown case_id %q", caseID)
		}
		if scenarioID != "" && m.ScenarioID != scenarioID {
			return Manifest{}, fmt.Errorf("case %q belongs to scenario %q, not %q", caseID, m.ScenarioID, scenarioID)
		}
		return m, nil
	}
	if scenarioID == "" {
		return Manifest{}, errors.New("scenario or case is required")
	}
	cases := r.CasesForFamily(scenarioID)
	if len(cases) == 0 {
		return Manifest{}, fmt.Errorf("scenario %q has no executable cases", scenarioID)
	}
	if len(cases) > 1 {
		return Manifest{}, fmt.Errorf("scenario %q has %d cases; select one with --case", scenarioID, len(cases))
	}
	return cases[0], nil
}
