// Package canonical provides deterministic JSON serialization and SHA-256
// helpers used for evidence hashes, argument digests and tool fingerprints.
package canonical

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// JSON returns compact, deterministic JSON. encoding/json sorts map keys and
// renders struct fields in declaration order; HTML escaping is disabled so the
// output matches Python's json.dumps(..., sort_keys=True, separators=(",", ":"),
// ensure_ascii=False) for the simple schemas used by the lab.
func JSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("canonical json: %w", err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// SHA256Hex returns the lowercase hex SHA-256 digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SHA256JSON hashes the canonical JSON form of v.
func SHA256JSON(v any) (string, error) {
	b, err := JSON(v)
	if err != nil {
		return "", err
	}
	return SHA256Hex(b), nil
}

// ValidSHA256 reports whether s is a 64-character lowercase hex digest.
func ValidSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// ErrInvalidDigest is returned when a digest is malformed.
var ErrInvalidDigest = errors.New("invalid sha256 digest")

// ValidateDigest checks that s is a valid SHA-256 digest.
func ValidateDigest(s string) error {
	if !ValidSHA256(s) {
		return fmt.Errorf("%w: %q", ErrInvalidDigest, s)
	}
	return nil
}
