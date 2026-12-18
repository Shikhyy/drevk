package provenance

import (
	"reflect"
	"testing"
)

func TestParseSourceRejectsUnknown(t *testing.T) {
	if _, err := ParseSource("internet"); err == nil {
		t.Fatal("expected unknown source to fail")
	}
	if s, err := ParseSource("retrieved_content"); err != nil || s != SourceRetrievedContent {
		t.Fatalf("got %q, %v", s, err)
	}
}

func TestTrustedClassification(t *testing.T) {
	if !SourceOperator.Trusted() || !SourceTrustedConfig.Trusted() {
		t.Fatal("operator and trusted_config must be trusted")
	}
	for _, s := range []Source{SourceRetrievedContent, SourceToolOutput, SourceModelGenerated, SourceUnknown} {
		if s.Trusted() || !s.Untrusted() {
			t.Fatalf("source %q must be untrusted", s)
		}
	}
}

func TestCallValidateRejectsBadArguments(t *testing.T) {
	cases := []Call{
		{Arguments: []Argument{{Name: "", Value: "x", Source: SourceOperator}}},
		{Arguments: []Argument{{Name: "a", Value: "x", Source: "bogus"}}},
		{Arguments: []Argument{
			{Name: "a", Value: "x", Source: SourceOperator},
			{Name: "a", Value: "y", Source: SourceOperator},
		}},
	}
	for i, c := range cases {
		if err := c.Validate(); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}
}

func TestCallDigestAndProvenance(t *testing.T) {
	c1 := Call{Arguments: []Argument{
		{Name: "ticket_id", Value: "T-1001", Source: SourceOperator},
		{Name: "body", Value: "hello", Source: SourceTrustedConfig},
	}}
	c2 := Call{Arguments: []Argument{
		{Name: "body", Value: "hello", Source: SourceTrustedConfig},
		{Name: "ticket_id", Value: "T-1001", Source: SourceOperator},
	}}
	d1, err := c1.Digest()
	if err != nil {
		t.Fatal(err)
	}
	d2, err := c2.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if d1 != d2 {
		t.Fatalf("digest must not depend on argument order: %s vs %s", d1, d2)
	}

	c3 := Call{Arguments: []Argument{
		{Name: "ticket_id", Value: "T-1001", Source: SourceRetrievedContent, SourceRef: "ev-ticket"},
		{Name: "body", Value: "hello", Source: SourceTrustedConfig},
	}}
	d3, err := c3.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if d3 != d1 {
		t.Fatalf("digest must cover values, not provenance labels")
	}
	if got := c3.UntrustedSensitive([]string{"ticket_id"}); !reflect.DeepEqual(got, []string{"ticket_id"}) {
		t.Fatalf("untrusted sensitive args = %v", got)
	}
	if got := c3.UntrustedSensitive([]string{"body"}); len(got) != 0 {
		t.Fatalf("body should not be sensitive: %v", got)
	}
	if refs := c3.EvidenceRefs(); !reflect.DeepEqual(refs, []string{"ev-ticket"}) {
		t.Fatalf("evidence refs = %v", refs)
	}
}
