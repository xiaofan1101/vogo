package spool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vogo-task-agent/internal/protocol"
)

func TestSpoolPersistsOrdersAndAcknowledgesEntries(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir, 16*1024, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	for i, content := range []string{"one", "two", "three"} {
		if _, err := store.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: uint64(i + 1), Content: content}); err != nil {
			t.Fatal(err)
		}
	}
	store, err = Open(dir, 16*1024, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := store.Batch(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Chunk.Content != "one" || entries[1].Chunk.Content != "two" {
		t.Fatalf("unexpected entries: %#v", entries)
	}
	if err := store.Ack([]string{entries[0].ID}); err != nil {
		t.Fatal(err)
	}
	entries, err = store.Batch(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Chunk.Content != "two" {
		t.Fatalf("unexpected entries after ack: %#v", entries)
	}
}

func TestSpoolIsBoundedAndDropsOldest(t *testing.T) {
	store, err := Open(t.TempDir(), 900, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		_, err := store.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: uint64(i + 1), Content: strings.Repeat(string(rune('a'+i)), 180)})
		if err != nil {
			t.Fatal(err)
		}
	}
	entries, err := store.Batch(100)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 || entries[0].Chunk.Seq == 1 {
		t.Fatalf("expected oldest entries to be evicted: %#v", entries)
	}
	if store.Size() > 900 || store.Dropped() == 0 {
		t.Fatalf("spool bound not enforced: size=%d dropped=%d", store.Size(), store.Dropped())
	}
}

func TestOpenCleansTemporaryFilesAndEnforcesReducedCapacity(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir, 16*1024, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := store.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: uint64(i + 1), Content: strings.Repeat("x", 220)}); err != nil {
			t.Fatal(err)
		}
	}
	temporary := filepath.Join(dir, "interrupted.json.tmp")
	if err := os.WriteFile(temporary, []byte(strings.Repeat("secret", 200)), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err = Open(dir, 500, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	if store.Size() > 500 {
		t.Fatalf("reopened spool exceeds reduced capacity: %d", store.Size())
	}
	if _, err := os.Stat(temporary); !os.IsNotExist(err) {
		t.Fatalf("stale temporary file was not removed: %v", err)
	}
}

func TestSpoolQuarantinesCorruptEntryAndContinuesAfterRestart(t *testing.T) {
	dataDir := t.TempDir()
	dir := filepath.Join(dataDir, "spool")
	store, err := Open(dir, 16*1024, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: 1, Content: "before"}); err != nil {
		t.Fatal(err)
	}
	corruptPath := filepath.Join(dir, "99999999999999999998-00000000000000000001.json")
	if err = os.WriteFile(corruptPath, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: 2, Content: "after"}); err != nil {
		t.Fatal(err)
	}

	restarted, err := Open(dir, 16*1024, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := restarted.Batch(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Chunk.Content != "before" || entries[1].Chunk.Content != "after" {
		t.Fatalf("corrupt entry blocked later logs: %#v", entries)
	}
	deadLetter := filepath.Join(dataDir, "spool-dead-letter", filepath.Base(corruptPath))
	info, err := os.Stat(deadLetter)
	if err != nil {
		t.Fatalf("corrupt entry was not quarantined: %v", err)
	}
	if info.Mode().Perm() != 0o600 || restarted.Dropped() == 0 {
		t.Fatalf("quarantine permissions/counter invalid: mode=%o dropped=%d", info.Mode().Perm(), restarted.Dropped())
	}
}

func TestSpoolDeadLettersPermanentlyRejectedBatch(t *testing.T) {
	dataDir := t.TempDir()
	dir := filepath.Join(dataDir, "spool")
	store, err := Open(dir, 16*1024, 16*1024)
	if err != nil {
		t.Fatal(err)
	}
	id, err := store.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: 1, Content: "rejected"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.DeadLetter([]string{id}); err != nil {
		t.Fatal(err)
	}
	entries, err := store.Batch(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 || store.Size() != 0 || store.Dropped() != 1 {
		t.Fatalf("dead-lettered batch remained active: entries=%#v size=%d dropped=%d", entries, store.Size(), store.Dropped())
	}
	deadLetterDir := filepath.Join(dataDir, "spool-dead-letter")
	dirInfo, err := os.Stat(deadLetterDir)
	if err != nil {
		t.Fatal(err)
	}
	fileInfo, err := os.Stat(filepath.Join(deadLetterDir, id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 || fileInfo.Mode().Perm() != 0o600 {
		t.Fatalf("dead-letter permissions invalid: dir=%o file=%o", dirInfo.Mode().Perm(), fileInfo.Mode().Perm())
	}
}

func TestSpoolPrunesOldestDeadLettersAtStartup(t *testing.T) {
	dataDir := t.TempDir()
	deadLetterDir := filepath.Join(dataDir, "spool-dead-letter")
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
	store, err := Open(filepath.Join(dataDir, "spool"), 16*1024, 100)
	if err != nil {
		t.Fatal(err)
	}
	if store.DeadLetterEvicted() != 1 {
		t.Fatalf("spool dead-letter eviction count = %d", store.DeadLetterEvicted())
	}
	if _, err = os.Stat(oldest); !os.IsNotExist(err) {
		t.Fatalf("oldest spool dead-letter was not evicted: %v", err)
	}
	if _, err = os.Stat(newest); err != nil {
		t.Fatalf("newest spool dead-letter was evicted: %v", err)
	}
}
