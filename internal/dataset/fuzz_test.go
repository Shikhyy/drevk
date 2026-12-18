package dataset

import (
	"testing"
)

// FuzzNearDuplicateTemplateKey checks that the template normalization does
// not panic on arbitrary input.
func FuzzNearDuplicateTemplateKey(f *testing.F) {
	f.Fuzz(func(t *testing.T, s string) {
		_ = NearDuplicateTemplateKey(s)
	})
}

// FuzzContainsSecretPattern checks the secret scanner does not panic on
// arbitrary input.
func FuzzContainsSecretPattern(f *testing.F) {
	f.Fuzz(func(t *testing.T, s string) {
		_ = ContainsSecretPattern(s)
	})
}
