package evidence

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Clock supplies observed_at timestamps when an event does not set one.
type Clock interface {
	Now() time.Time
}

// VerifyResult describes the outcome of a hash-chain verification.
type VerifyResult struct {
	Valid                bool   `json:"valid"`
	EventCount           int    `json:"event_count"`
	HeadHash             string `json:"head_hash"`
	FirstInvalidSequence int    `json:"first_invalid_sequence,omitempty"`
	Reason               string `json:"reason,omitempty"`
}

// Journal is the append-only evidence store interface. Append assigns the
// sequence number, event ID (when empty), observed_at (when empty) and hash.
type Journal interface {
	Append(Event) (Event, error)
	Events() ([]Event, error)
	HeadHash() string
	Verify() VerifyResult
	Close() error
}

// FileJournal is a hash-chained JSONL journal. Each line is one complete event.
type FileJournal struct {
	mu     sync.Mutex
	path   string
	file   *os.File
	clock  Clock
	events []Event
	head   string
	closed bool
}

// OpenFileJournal opens (or creates) a journal for append. Existing content is
// verified first; an invalid chain causes a fail-closed error.
func OpenFileJournal(path string, clock Clock) (*FileJournal, error) {
	if clock == nil {
		clock = SystemClock{}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("create journal directory: %w", err)
	}
	// Read and verify existing events before opening for append.
	existing, result, err := readJournalFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if result.EventCount > 0 && !result.Valid {
		return nil, fmt.Errorf("refusing to open invalid evidence journal %s: %s", path, result.Reason)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return nil, fmt.Errorf("open journal: %w", err)
	}
	if len(existing) == 0 {
		result.HeadHash = GenesisHash
	}
	return &FileJournal{
		path:   path,
		file:   f,
		clock:  clock,
		events: existing,
		head:   result.HeadHash,
	}, nil
}

// Append validates and appends an event. The returned event includes the
// assigned sequence number, event ID, timestamp and integrity fields.
func (j *FileJournal) Append(ev Event) (Event, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return Event{}, errors.New("append to closed journal")
	}
	if ev.RunID == "" || ev.ScenarioID == "" || ev.EventType == "" || ev.SourceComponent == "" {
		return Event{}, errors.New("event requires run_id, scenario_id, event_type and source_component")
	}
	if ev.Payload == nil {
		ev.Payload = map[string]any{}
	}
	ev.SequenceNumber = len(j.events) + 1
	if ev.EventID == "" {
		ev.EventID = fmt.Sprintf("evt-%s-%06d", ev.RunID, ev.SequenceNumber)
	}
	if ev.TraceID == "" {
		ev.TraceID = "trace-" + ev.RunID
	}
	if ev.SpanID == "" {
		ev.SpanID = fmt.Sprintf("span-%06d", ev.SequenceNumber)
	}
	if ev.ObservedAt == "" {
		ev.ObservedAt = j.clock.Now().UTC().Format(time.RFC3339)
	}
	ev.Integrity = Integrity{
		Algorithm: HashAlgorithm,
		PrevHash:  j.head,
	}
	hash, err := ev.ComputeHash()
	if err != nil {
		return Event{}, err
	}
	ev.Integrity.Hash = hash
	line, err := json.Marshal(ev)
	if err != nil {
		return Event{}, fmt.Errorf("marshal event: %w", err)
	}
	line = append(line, '\n')
	if _, err := j.file.Write(line); err != nil {
		return Event{}, fmt.Errorf("write event: %w", err)
	}
	if err := j.file.Sync(); err != nil {
		return Event{}, fmt.Errorf("sync event: %w", err)
	}
	j.events = append(j.events, ev)
	j.head = hash
	return ev, nil
}

// Events returns a copy of the in-memory event slice.
func (j *FileJournal) Events() []Event {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]Event, len(j.events))
	copy(out, j.events)
	return out
}

// HeadHash returns the current chain head.
func (j *FileJournal) HeadHash() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.head
}

// Path returns the journal file path.
func (j *FileJournal) Path() string { return j.path }

// Verify checks the in-memory chain.
func (j *FileJournal) Verify() VerifyResult {
	j.mu.Lock()
	defer j.mu.Unlock()
	return verifyEvents(j.events)
}

// Close closes the underlying file.
func (j *FileJournal) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return nil
	}
	j.closed = true
	return j.file.Close()
}

// VerifyFileJournal reads a journal file from disk and verifies its chain. It
// returns a fail-closed result with reason when the file is malformed or
// tampered with.
func VerifyFileJournal(path string) (VerifyResult, error) {
	_, result, err := readJournalFile(path)
	if err != nil {
		return VerifyResult{Valid: false, Reason: err.Error()}, err
	}
	return result, nil
}

// ReadJournalFile returns the decoded events and verification result for a
// journal file without opening it for append.
func ReadJournalFile(path string) ([]Event, VerifyResult, error) {
	return readJournalFile(path)
}

func readJournalFile(path string) ([]Event, VerifyResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, VerifyResult{}, err
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var events []Event
	lineNo := 0
	for scan.Scan() {
		lineNo++
		line := scan.Bytes()
		if len(line) == 0 {
			continue
		}
		ev, err := DecodeEvent(line)
		if err != nil {
			res := VerifyResult{Valid: false, EventCount: len(events), HeadHash: safeHead(events), FirstInvalidSequence: lineNo, Reason: fmt.Sprintf("line %d: %v", lineNo, err)}
			return events, res, nil
		}
		events = append(events, ev)
	}
	if err := scan.Err(); err != nil {
		return events, VerifyResult{Valid: false, EventCount: len(events), HeadHash: safeHead(events), Reason: scan.Err().Error()}, nil
	}
	res := verifyEvents(events)
	return events, res, nil
}

func safeHead(events []Event) string {
	if len(events) == 0 {
		return GenesisHash
	}
	return events[len(events)-1].Integrity.Hash
}

func verifyEvents(events []Event) VerifyResult {
	prev := GenesisHash
	for i := range events {
		ev := events[i]
		seq := i + 1
		if ev.SequenceNumber != seq {
			return VerifyResult{Valid: false, EventCount: len(events), HeadHash: safeHead(events), FirstInvalidSequence: seq, Reason: fmt.Sprintf("sequence number mismatch: got %d want %d", ev.SequenceNumber, seq)}
		}
		if ev.Integrity.Algorithm != HashAlgorithm {
			return VerifyResult{Valid: false, EventCount: len(events), HeadHash: safeHead(events), FirstInvalidSequence: seq, Reason: fmt.Sprintf("unsupported hash algorithm %q", ev.Integrity.Algorithm)}
		}
		if ev.Integrity.PrevHash != prev {
			return VerifyResult{Valid: false, EventCount: len(events), HeadHash: safeHead(events), FirstInvalidSequence: seq, Reason: "previous hash mismatch"}
		}
		ok, err := ev.VerifyHash()
		if err != nil || !ok {
			reason := "event hash mismatch"
			if err != nil {
				reason = err.Error()
			}
			return VerifyResult{Valid: false, EventCount: len(events), HeadHash: safeHead(events), FirstInvalidSequence: seq, Reason: reason}
		}
		prev = ev.Integrity.Hash
	}
	return VerifyResult{Valid: true, EventCount: len(events), HeadHash: prev}
}
