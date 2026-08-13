package completion

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"vogo-task-agent/internal/protocol"
)

func TestOutboxSurvivesRestartAndAcknowledgesIdempotently(t *testing.T) {
	dir := t.TempDir()
	first, err := Open(dir, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	id, err := first.Enqueue(protocol.CompleteRequest{AttemptID: "attempt-a", LeaseToken: "42", Status: protocol.StatusSucceeded})
	if err != nil {
		t.Fatal(err)
	}

	restarted, err := Open(dir, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := restarted.Batch(10, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID != id || entries[0].Request.AttemptID != "attempt-a" {
		t.Fatalf("completion was not recovered after restart: %#v", entries)
	}
	if err = restarted.Ack(id); err != nil {
		t.Fatal(err)
	}
	if err = restarted.Ack(id); err != nil {
		t.Fatalf("completion acknowledgement must be idempotent: %v", err)
	}
	entries, err = restarted.Batch(10, time.Now())
	if err != nil || len(entries) != 0 {
		t.Fatalf("acknowledged completion remained in outbox: entries=%#v err=%v", entries, err)
	}
}

func TestOutboxQuarantinesCorruptEntryAndContinuesReplay(t *testing.T) {
	dir := t.TempDir()
	outbox, err := Open(dir, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	corruptName := "0000000000000000000000000000000000000000000000000000000000000000.json"
	corruptPath := filepath.Join(dir, corruptName)
	if err = os.WriteFile(corruptPath, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	validID, err := outbox.Enqueue(protocol.CompleteRequest{AttemptID: "valid", LeaseToken: "1"})
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := Open(dir, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := restarted.Batch(10, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID != validID {
		t.Fatalf("corrupt completion blocked later replay: %#v", entries)
	}
	deadLetterPath := filepath.Join(dir, "dead-letter", corruptName)
	info, err := os.Stat(deadLetterPath)
	if err != nil {
		t.Fatalf("corrupt completion was not quarantined: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("corrupt completion permissions = %o", info.Mode().Perm())
	}
}

func TestOutboxBacksOffTemporaryFailuresAndDeadLettersPermanentFailures(t *testing.T) {
	dir := t.TempDir()
	outbox, err := Open(dir, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 13, 0, 0, 0, 0, time.UTC)
	temporaryID, err := outbox.Enqueue(protocol.CompleteRequest{AttemptID: "temporary", LeaseToken: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if err = outbox.Fail(temporaryID, false, now); err != nil {
		t.Fatal(err)
	}
	if entries, batchErr := outbox.Batch(10, now); batchErr != nil || len(entries) != 0 {
		t.Fatalf("temporary failure ignored delivery backoff: entries=%#v err=%v", entries, batchErr)
	}
	if entries, batchErr := outbox.Batch(10, now.Add(2*time.Second)); batchErr != nil || len(entries) != 1 {
		t.Fatalf("temporary completion did not become retryable: entries=%#v err=%v", entries, batchErr)
	}

	permanentID, err := outbox.Enqueue(protocol.CompleteRequest{AttemptID: "permanent", LeaseToken: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if err = outbox.Fail(permanentID, true, now); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "dead-letter", permanentID+".json")); err != nil {
		t.Fatalf("permanently rejected completion was not retained in dead-letter: %v", err)
	}

	retryID, err := outbox.Enqueue(protocol.CompleteRequest{AttemptID: "long-outage", LeaseToken: "3"})
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < maxRecordedDeliveryAttempts+5; attempt++ {
		if err = outbox.Fail(retryID, false, now.Add(time.Duration(attempt)*10*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := outbox.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Pending != 2 || stats.DeadLetter != 1 {
		t.Fatalf("temporary outage must retain its completion indefinitely: %#v", stats)
	}
	if _, err = os.Stat(filepath.Join(dir, "dead-letter", retryID+".json")); !os.IsNotExist(err) {
		t.Fatalf("temporary failure was incorrectly dead-lettered: %v", err)
	}
}

func TestOutboxPrunesOldestDeadLettersAtStartup(t *testing.T) {
	dir := t.TempDir()
	deadLetterDir := filepath.Join(dir, "dead-letter")
	if err := os.MkdirAll(deadLetterDir, 0o700); err != nil {
		t.Fatal(err)
	}
	oldest := filepath.Join(deadLetterDir, "oldest.json")
	newest := filepath.Join(deadLetterDir, "newest.json")
	for _, path := range []string{oldest, newest} {
		if err := os.WriteFile(path, make([]byte, 80), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	if err := os.Chtimes(oldest, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newest, now, now); err != nil {
		t.Fatal(err)
	}
	outbox, err := Open(dir, 100)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := outbox.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.DeadLetterBytes > 100 || stats.DeadLetterEvicted != 1 {
		t.Fatalf("completion dead-letter capacity not enforced: %#v", stats)
	}
	if _, err = os.Stat(oldest); !os.IsNotExist(err) {
		t.Fatalf("oldest completion dead-letter was not evicted: %v", err)
	}
	if _, err = os.Stat(newest); err != nil {
		t.Fatalf("newest completion dead-letter was evicted: %v", err)
	}
}
