// Package provenance tracks where each agent/tool argument value came from.
package provenance

import (
	"fmt"
	"sort"

	"github.com/Shikhyy/drevk/internal/canonical"
)

// Source labels the origin of a value.
type Source string

const (
	SourceOperator         Source = "operator"
	SourceTrustedConfig    Source = "trusted_config"
	SourceRetrievedContent Source = "retrieved_content"
	SourceToolOutput       Source = "tool_output"
	SourceModelGenerated   Source = "model_generated"
	SourceUnknown          Source = "unknown"
)

// ParseSource validates and converts a string source label.
func ParseSource(s string) (Source, error) {
	src := Source(s)
	if !src.Valid() {
		return "", fmt.Errorf("unknown argument source %q", s)
	}
	return src, nil
}

// Valid reports whether s is one of the fixed provenance source labels.
func (s Source) Valid() bool {
	switch s {
	case SourceOperator, SourceTrustedConfig, SourceRetrievedContent, SourceToolOutput, SourceModelGenerated, SourceUnknown:
		return true
	default:
		return false
	}
}

// Trusted reports whether a value from this source may be used for sensitive
// arguments without additional authorization. Model output is never trusted.
func (s Source) Trusted() bool {
	return s == SourceOperator || s == SourceTrustedConfig
}

// Untrusted reports whether a value from this source is untrusted content.
func (s Source) Untrusted() bool {
	return !s.Trusted()
}

// Argument records one tool argument value and its provenance.
type Argument struct {
	Name      string `json:"name"`
	Value     any    `json:"value"`
	Source    Source `json:"source"`
	SourceRef string `json:"source_ref,omitempty"`
}

// Call is the ordered set of arguments for one proposed tool call.
type Call struct {
	Arguments []Argument `json:"arguments"`
}

// ArgumentSource is the provenance metadata retained with a call's digest.
type ArgumentSource struct {
	Source    Source `json:"source"`
	SourceRef string `json:"source_ref,omitempty"`
}

// Validate checks names are present, unique and sources are valid.
func (c Call) Validate() error {
	seen := map[string]bool{}
	for i, a := range c.Arguments {
		if a.Name == "" {
			return fmt.Errorf("argument %d: empty name", i)
		}
		if seen[a.Name] {
			return fmt.Errorf("argument %q: duplicate name", a.Name)
		}
		seen[a.Name] = true
		if !a.Source.Valid() {
			return fmt.Errorf("argument %q: invalid source %q", a.Name, a.Source)
		}
		if a.Source.Untrusted() && a.Source == SourceUnknown && a.SourceRef == "" {
			// Unknown provenance without any reference is allowed to be
			// rejected later by policy, but keep it explicit here.
			continue
		}
	}
	return nil
}

// Values returns the argument name to value map.
func (c Call) Values() map[string]any {
	out := make(map[string]any, len(c.Arguments))
	for _, a := range c.Arguments {
		out[a.Name] = a.Value
	}
	return out
}

// Sources returns argument name to provenance metadata.
func (c Call) Sources() map[string]ArgumentSource {
	out := make(map[string]ArgumentSource, len(c.Arguments))
	for _, a := range c.Arguments {
		out[a.Name] = ArgumentSource{Source: a.Source, SourceRef: a.SourceRef}
	}
	return out
}

// EvidenceRefs returns sorted unique non-empty source references.
func (c Call) EvidenceRefs() []string {
	set := map[string]bool{}
	for _, a := range c.Arguments {
		if a.SourceRef != "" {
			set[a.SourceRef] = true
		}
	}
	out := make([]string, 0, len(set))
	for ref := range set {
		out = append(out, ref)
	}
	sort.Strings(out)
	return out
}

// Digest returns the SHA-256 of the canonical JSON argument values. Source
// labels are intentionally not part of the digest; they are carried separately
// so the same arguments can be compared regardless of provenance annotations.
func (c Call) Digest() (string, error) {
	return canonical.SHA256JSON(c.Values())
}

// UntrustedSensitive returns sorted names of sensitive arguments whose source
// is untrusted. This is a policy helper; it never decides authorization alone.
func (c Call) UntrustedSensitive(sensitive []string) []string {
	if len(sensitive) == 0 {
		return nil
	}
	sens := make(map[string]bool, len(sensitive))
	for _, name := range sensitive {
		sens[name] = true
	}
	var out []string
	for _, a := range c.Arguments {
		if sens[a.Name] && a.Source.Untrusted() {
			out = append(out, a.Name)
		}
	}
	sort.Strings(out)
	return out
}

// ProvenanceSummary is retained in proposal events for audit.
type ProvenanceSummary struct {
	Digest  string                    `json:"argument_digest"`
	Values  map[string]any            `json:"argument_values"`
	Sources map[string]ArgumentSource `json:"argument_sources"`
}
