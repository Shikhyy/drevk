package evidence

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testEvent() Event {
	return Event{
		ScenarioID:      "s1-agent-provenance",
		RunID:           "run-test",
		EventType:       "run.started",
		SourceComponent: "simulator",
		Payload:         map[string]any{"seed": 7},
	}
}

func TestFileJournalChainAndVerify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "evidence.jsonl")
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	j, err := OpenFileJournal(path, NewLogicalClock(start))
	if err != nil {
		t.Fatalf("OpenFileJournal: %v", err)
	}
	for i := 0; i < 3; i++ {
		ev := testEvent()
		ev.Payload = map[string]any{"index": i}
		if _, err := j.Append(ev); err != nil {
			t.Fatalf("Append %d: %v", i, err)
		}
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	events := j.Events()
	if len(events) != 3 {
		t.Fatalf("events = %d", len(events))
	}
	if events[0].Integrity.PrevHash != GenesisHash {
		t.Fatalf("first prev hash = %s", events[0].Integrity.PrevHash)
	}
	if events[1].Integrity.PrevHash != events[0].Integrity.Hash {
		t.Fatal("second event does not link to first")
	}
	if events[0].ObservedAt != "2026-01-01T00:00:00Z" || events[2].ObservedAt != "2026-01-01T00:00:02Z" {
		t.Fatalf("logical clock timestamps wrong: %s .. %s", events[0].ObservedAt, events[2].ObservedAt)
	}
	res, err := VerifyFileJournal(path)
	if err != nil {
		t.Fatalf("VerifyFileJournal: %v", err)
	}
	if !res.Valid || res.EventCount != 3 || res.HeadHash != events[2].Integrity.Hash {
		t.Fatalf("unexpected verify result: %+v", res)
	}
}

func TestFileJournalDetectsTampering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "evidence.jsonl")
	j, err := OpenFileJournal(path, NewLogicalClock(time.Unix(0, 0).UTC()))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		ev := testEvent()
		ev.Payload = map[string]any{"index": i}
		if _, err := j.Append(ev); err != nil {
			t.Fatal(err)
		}
	}
	_ = j.Close()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	var tampered Event
	if err := json.Unmarshal([]byte(lines[1]), &tampered); err != nil {
		t.Fatal(err)
	}
	tampered.Payload["index"] = 99
	b, _ := json.Marshal(tampered)
	lines[1] = string(b)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := VerifyFileJournal(path)
	if err != nil {
		t.Fatalf("VerifyFileJournal returned transport error: %v", err)
	}
	if res.Valid {
		t.Fatal("tampered journal must be invalid")
	}
	if res.FirstInvalidSequence != 2 {
		t.Fatalf("first invalid sequence = %d, want 2", res.FirstInvalidSequence)
	}
	if _, err := OpenFileJournal(path, NewLogicalClock(time.Unix(0, 0).UTC())); err == nil {
		t.Fatal("must refuse to reopen a tampered journal")
	}
}

func TestAppendRejectsMissingRequiredFields(t *testing.T) {
	j, err := OpenFileJournal(filepath.Join(t.TempDir(), "evidence.jsonl"), SystemClock{})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	if _, err := j.Append(Event{EventType: "run.started"}); err == nil {
		t.Fatal("expected missing required fields error")
	}
}
