// Package evidence implements the append-only, hash-chained event journal used
// as DREVK's local tamper-evident evidence ledger.
package evidence

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Shikhyy/drevk/internal/canonical"
)

const (
	HashAlgorithm = "sha256"
	// GenesisHash is the previous-hash value for the first event in a chain.
	GenesisHash  = "0000000000000000000000000000000000000000000000000000000000000000"
	ClockLogical = "logical"
	ClockSystem  = "system"
)

// Integrity holds the hash-chain fields for an event.
type Integrity struct {
	Algorithm string `json:"algorithm"`
	PrevHash  string `json:"prev_hash"`
	Hash      string `json:"hash"`
}

// Event is the canonical evidence envelope. Payload is arbitrary JSON data.
type Event struct {
	EventID         string         `json:"event_id"`
	ScenarioID      string         `json:"scenario_id"`
	RunID           string         `json:"run_id"`
	TraceID         string         `json:"trace_id"`
	SpanID          string         `json:"span_id,omitempty"`
	EventType       string         `json:"event_type"`
	SourceComponent string         `json:"source_component"`
	ObservedAt      string         `json:"observed_at"`
	SequenceNumber  int            `json:"sequence_number"`
	Payload         map[string]any `json:"payload"`
	Integrity       Integrity      `json:"integrity"`
}

// hashInput is the canonical subset of an event covered by the event hash.
// Integrity.Hash is excluded; Integrity.Algorithm and Integrity.PrevHash are
// included so algorithm or chain-link substitutions invalidate the hash.
type hashInput struct {
	EventID         string         `json:"event_id"`
	ScenarioID      string         `json:"scenario_id"`
	RunID           string         `json:"run_id"`
	TraceID         string         `json:"trace_id"`
	SpanID          string         `json:"span_id,omitempty"`
	EventType       string         `json:"event_type"`
	SourceComponent string         `json:"source_component"`
	ObservedAt      string         `json:"observed_at"`
	SequenceNumber  int            `json:"sequence_number"`
	Payload         map[string]any `json:"payload"`
	Algorithm       string         `json:"algorithm"`
	PrevHash        string         `json:"prev_hash"`
}

// ComputeHash returns the SHA-256 hash of the event excluding Integrity.Hash.
func (e Event) ComputeHash() (string, error) {
	in := hashInput{
		EventID:         e.EventID,
		ScenarioID:      e.ScenarioID,
		RunID:           e.RunID,
		TraceID:         e.TraceID,
		SpanID:          e.SpanID,
		EventType:       e.EventType,
		SourceComponent: e.SourceComponent,
		ObservedAt:      e.ObservedAt,
		SequenceNumber:  e.SequenceNumber,
		Payload:         e.Payload,
		Algorithm:       e.Integrity.Algorithm,
		PrevHash:        e.Integrity.PrevHash,
	}
	b, err := canonical.JSON(in)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// VerifyHash reports whether the stored hash matches the recomputed hash.
func (e Event) VerifyHash() (bool, error) {
	if !canonical.ValidSHA256(e.Integrity.Hash) {
		return false, fmt.Errorf("event %s: invalid stored hash %q", e.EventID, e.Integrity.Hash)
	}
	expected, err := e.ComputeHash()
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(e.Integrity.Hash)) == 1, nil
}

// DecodeEvent decodes one JSON event while preserving number precision.
func DecodeEvent(data []byte) (Event, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var ev Event
	if err := dec.Decode(&ev); err != nil {
		return Event{}, fmt.Errorf("decode event: %w", err)
	}
	// Ensure there is no trailing non-whitespace data.
	if dec.More() {
		return Event{}, errors.New("decode event: unexpected trailing data")
	}
	return ev, nil
}

// LogicalClock returns deterministic increasing timestamps: start, start+step, ...
type LogicalClock struct {
	start time.Time
	step  time.Duration
	next  int64
}

// NewLogicalClock returns a deterministic clock starting at start with a
// one-second step between reads.
func NewLogicalClock(start time.Time) *LogicalClock {
	return &LogicalClock{start: start.UTC(), step: time.Second}
}

// Now returns the next logical timestamp.
func (c *LogicalClock) Now() time.Time {
	if c.step <= 0 {
		c.step = time.Second
	}
	t := c.start.Add(time.Duration(c.next) * c.step)
	c.next++
	return t.UTC()
}

// SystemClock returns the current UTC time.
type SystemClock struct{}

// Now implements Clock.
func (SystemClock) Now() time.Time { return time.Now().UTC() }
