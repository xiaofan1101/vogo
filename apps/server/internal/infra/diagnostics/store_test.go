package diagnostics

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"vogo/internal/base/i18n"
	"vogo/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func newTestStore(t *testing.T) *Store {
	t.Helper()
	root := t.TempDir()
	return NewStore(func() string { return root })
}

func testRecord(id string, status Status, createdAt time.Time) Record {
	return Record{
		ID: id, TenantID: "acme", TargetType: TargetAgent, TargetID: "77", TargetName: "agent-a",
		ProfileTypes: []ProfileType{ProfileCPU, ProfileHeap}, Seconds: 30, Status: status, CreatedAt: createdAt,
		Deadline: DeadlineFor(createdAt, []ProfileType{ProfileCPU, ProfileHeap}, 30),
	}
}

func TestStoreListsRecordsNewestFirstAndDeletesAllFiles(t *testing.T) {
	store := newTestStore(t)
	now := time.Now()
	for index, id := range []string{"1", "2", "3"} {
		if err := store.Create(testRecord(id, StatusPending, now.Add(time.Duration(index)*time.Minute))); err != nil {
			t.Fatal(err)
		}
	}
	records, err := store.List("acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 || records[0].ID != "3" || records[2].ID != "1" {
		t.Fatalf("records = %+v, want newest first", records)
	}
	if empty, err := store.List("other"); err != nil || len(empty) != 0 {
		t.Fatalf("a tenant without files lists %v, %v; want nothing", empty, err)
	}

	if err := store.Delete("acme", "2"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load("acme", "2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted record load error = %v, want ErrNotFound", err)
	}
}

func TestStoreRejectsPathsOutsideItsDirectory(t *testing.T) {
	store := newTestStore(t)
	for _, tenant := range []string{"../etc", "a/b", ""} {
		if _, err := store.Load(tenant, "1"); err == nil || errors.Is(err, ErrNotFound) {
			t.Fatalf("tenant %q must be rejected, got %v", tenant, err)
		}
	}
	for _, id := range []string{"../1", "1.json", "abc", ""} {
		if _, err := store.BundlePath("acme", id); err == nil {
			t.Fatalf("id %q must be rejected", id)
		}
	}
}

func TestWriteBundleCompletesTheRecordAndEnforcesTheSizeLimit(t *testing.T) {
	store := newTestStore(t)
	now := time.Now()
	if err := store.Create(testRecord("1", StatusCollecting, now)); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteBundle("acme", "1", func(w io.Writer) error {
		_, err := w.Write([]byte("profile"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	record, err := store.Load("acme", "1")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("profile"))
	if record.Status != StatusDone || record.Size != 7 || record.SHA256 != hex.EncodeToString(sum[:]) || record.FinishedAt == nil {
		t.Fatalf("record = %+v, want done with size and digest", record)
	}

	if err := store.Create(testRecord("2", StatusCollecting, now)); err != nil {
		t.Fatal(err)
	}
	err = store.WriteBundle("acme", "2", func(w io.Writer) error {
		_, err := w.Write(make([]byte, MaxFileBytes+1))
		return err
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("oversized profile error = %v, want ErrFileTooLarge", err)
	}
	part, _ := store.path("acme", "2", ".part")
	if _, statErr := os.Stat(part); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("oversized partial file must be removed, stat error = %v", statErr)
	}
}

func TestAgentUploadAcceptsChunksInOrderAndVerifiesTheDigest(t *testing.T) {
	store := newTestStore(t)
	if err := store.Create(testRecord("1", StatusCollecting, time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendChunk("acme", "1", 1, []byte("late")); !errors.Is(err, ErrChunkOutOfOrder) {
		t.Fatalf("chunk 1 before chunk 0 error = %v, want ErrChunkOutOfOrder", err)
	}
	bundle := testBundle(t, map[string]string{"cpu.pb.gz": "cpu-profile", "heap.pb.gz": "heap-profile"})
	half := len(bundle) / 2
	for seq, chunk := range [][]byte{bundle[:half], bundle[half:]} {
		if err := store.AppendChunk("acme", "1", seq, chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.AppendChunk("acme", "1", 1, []byte("again")); !errors.Is(err, ErrChunkOutOfOrder) {
		t.Fatalf("repeated chunk error = %v, want ErrChunkOutOfOrder", err)
	}
	sum := sha256.Sum256(bundle)
	if err := store.FinishUpload("acme", "1", int64(len(bundle)), hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	path, _ := store.BundlePath("acme", "1")
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, bundle) {
		t.Fatalf("bundle differs from the uploaded chunks: %v", err)
	}
	if heap, err := store.OpenProfile("acme", "1", ProfileHeap); err != nil || string(heap) != "heap-profile" {
		t.Fatalf("heap entry = %q, %v", heap, err)
	}
	if _, err := store.OpenProfile("acme", "1", ProfileMutex); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing entry error = %v, want ErrNotFound", err)
	}
	if err := store.AppendChunk("acme", "1", 2, []byte("x")); !errors.Is(err, ErrChunkOutOfOrder) {
		t.Fatalf("chunk after completion error = %v, want ErrChunkOutOfOrder", err)
	}
}

func testBundle(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, name := range []string{"cpu.pb.gz", "heap.pb.gz", "goroutine.pb.gz", "mutex.pb.gz", "block.pb.gz"} {
		content, ok := entries[name]
		if !ok {
			continue
		}
		entry, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestAgentUploadMustHoldExactlyTheSelectedProfiles(t *testing.T) {
	store := newTestStore(t)
	for index, entries := range []map[string]string{
		{"cpu.pb.gz": "x"},
		{"cpu.pb.gz": "x", "heap.pb.gz": "y", "mutex.pb.gz": "z"},
		nil,
	} {
		id := strconv.Itoa(index + 1)
		if err := store.Create(testRecord(id, StatusCollecting, time.Now())); err != nil {
			t.Fatal(err)
		}
		data := []byte("not a zip")
		if entries != nil {
			data = testBundle(t, entries)
		}
		if err := store.AppendChunk("acme", id, 0, data); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if err := store.FinishUpload("acme", id, int64(len(data)), hex.EncodeToString(sum[:])); !errors.Is(err, ErrInvalidBundle) {
			t.Fatalf("bundle %d error = %v, want ErrInvalidBundle", index, err)
		}
	}
}

func TestAgentUploadRejectsAWrongDigestAndLateChunks(t *testing.T) {
	store := newTestStore(t)
	if err := store.Create(testRecord("1", StatusCollecting, time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendChunk("acme", "1", 0, []byte("abc")); err != nil {
		t.Fatal(err)
	}
	if err := store.FinishUpload("acme", "1", 3, hex.EncodeToString(make([]byte, 32))); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("wrong digest error = %v, want ErrChecksumMismatch", err)
	}

	expired := testRecord("2", StatusCollecting, time.Now().Add(-time.Hour))
	if err := store.Create(expired); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendChunk("acme", "2", 0, []byte("abc")); !errors.Is(err, ErrChunkOutOfOrder) {
		t.Fatalf("chunk past the deadline error = %v, want ErrChunkOutOfOrder", err)
	}
}

func TestFailKeepsFinishedRecordsAndRemovesPartialUploads(t *testing.T) {
	store := newTestStore(t)
	if err := store.Create(testRecord("1", StatusCollecting, time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendChunk("acme", "1", 0, []byte("abc")); err != nil {
		t.Fatal(err)
	}
	if err := store.Fail("acme", "1", i18n.M("diagnostics.error_agent_failed"), "boom"); err != nil {
		t.Fatal(err)
	}
	record, _ := store.Load("acme", "1")
	if record.Status != StatusFailed || record.ErrorKey != "diagnostics.error_agent_failed" || record.ErrorText != "boom" {
		t.Fatalf("record = %+v, want failed with the reason", record)
	}
	part, _ := store.path("acme", "1", ".part")
	if _, err := os.Stat(part); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial upload must be removed, stat error = %v", err)
	}

	if err := store.Create(testRecord("2", StatusDone, time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := store.Fail("acme", "2", i18n.M("diagnostics.error_collect_failed"), ""); err != nil {
		t.Fatal(err)
	}
	if record, _ := store.Load("acme", "2"); record.Status != StatusDone {
		t.Fatalf("finished record status = %s, want done", record.Status)
	}
}

func TestCleanupRemovesFilesOlderThanTheRetention(t *testing.T) {
	store := newTestStore(t)
	now := time.Now()
	for _, id := range []string{"1", "2"} {
		if err := store.Create(testRecord(id, StatusDone, now)); err != nil {
			t.Fatal(err)
		}
	}
	old := now.Add(-Retention - time.Hour)
	for _, name := range []string{"1.json", "1.zip", "9.part"} {
		path := filepath.Join(store.root(), "acme", name)
		if name != "1.json" {
			if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := store.Cleanup(now)
	if err != nil || removed != 1 {
		t.Fatalf("cleanup removed %d, %v; want 1 record", removed, err)
	}
	entries, _ := os.ReadDir(filepath.Join(store.root(), "acme"))
	if len(entries) != 1 || entries[0].Name() != "2.json" {
		t.Fatalf("remaining files = %v, want only the recent record", entries)
	}
}

func TestDisplayStatusShowsExpiredOnlyForUnfinishedRecordsPastTheDeadline(t *testing.T) {
	createdAt := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	deadline := DeadlineFor(createdAt, []ProfileType{ProfileCPU, ProfileMutex, ProfileHeap}, 30)
	if want := createdAt.Add(PickupTimeout + UploadTimeout + 30*time.Second); !deadline.Equal(want) {
		t.Fatalf("cpu deadline = %s, want %s", deadline, want)
	}
	if snapshot := DeadlineFor(createdAt, []ProfileType{ProfileHeap, ProfileGoroutine}, 30); !snapshot.Equal(createdAt.Add(PickupTimeout + UploadTimeout)) {
		t.Fatalf("heap deadline = %s, want no collection window", snapshot)
	}
	after := deadline.Add(time.Second)
	for status, want := range map[Status]Status{
		StatusPending: StatusExpired, StatusCollecting: StatusExpired, StatusDone: StatusDone, StatusFailed: StatusFailed,
	} {
		record := Record{Status: status, Deadline: deadline}
		if got := record.DisplayStatus(after); got != want {
			t.Fatalf("%s past the deadline displays %s, want %s", status, got, want)
		}
		if record.InFlight(after) {
			t.Fatalf("%s past the deadline must not count as in flight", status)
		}
	}
	if !(Record{Status: StatusPending, Deadline: deadline}).InFlight(createdAt) {
		t.Fatal("a pending record before its deadline is in flight")
	}
}
