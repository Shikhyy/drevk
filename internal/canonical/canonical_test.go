package canonical

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestJSONIsCompactAndDeterministic(t *testing.T) {
	v := map[string]any{"b": 2, "a": 1, "nested": map[string]any{"y": true, "x": "value"}}
	got, err := JSON(v)
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	want := `{"a":1,"b":2,"nested":{"x":"value","y":true}}`
	if string(got) != want {
		t.Fatalf("got %s want %s", got, want)
	}
	got2, err := JSON(v)
	if err != nil {
		t.Fatalf("JSON second: %v", err)
	}
	if string(got2) != string(got) {
		t.Fatalf("JSON not deterministic: %s != %s", got2, got)
	}
}

func TestSHA256JSONMatchesContentHash(t *testing.T) {
	got, err := SHA256JSON(map[string]any{"a": 1})
	if err != nil {
		t.Fatalf("SHA256JSON: %v", err)
	}
	sum := sha256.Sum256([]byte(`{"a":1}`))
	want := hex.EncodeToString(sum[:])
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if !ValidSHA256(got) {
		t.Fatalf("expected valid sha256 hex")
	}
}

func TestValidateDigestRejectsMalformed(t *testing.T) {
	if err := ValidateDigest("abc"); err == nil {
		t.Fatal("expected error for short digest")
	}
	upper := "ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789"
	if err := ValidateDigest(upper); err == nil {
		t.Fatal("expected error for uppercase digest")
	}
}
