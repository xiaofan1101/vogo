package diagnostics

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/library/i18n"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// newStoreTenant 建一个测试租户，结束时删掉它的诊断采集和分片。
func newStoreTenant(t *testing.T) string {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.diagnostic_capture_chunk WHERE tenant_id=$1",
			"DELETE FROM shared.diagnostic_capture WHERE tenant_id=$1",
		} {
			if _, err := g.DB().Exec(context.Background(), query, tenantID); err != nil {
				t.Errorf("cleanup diagnostics fixture: %v", err)
			}
		}
	})
	return tenantID
}

func newID() string {
	return strconv.FormatInt(snowflake.GenID(), 10)
}

func testRecord(tenantID, id string, status Status, createdAt time.Time) Record {
	return Record{
		ID: id, TenantID: tenantID, TargetType: TargetAgent, TargetID: "77", TargetName: "agent-a",
		ProfileTypes: []ProfileType{ProfileCPU, ProfileHeap}, Seconds: 30, Status: status, CreatedAt: createdAt,
		Deadline: DeadlineFor(createdAt, []ProfileType{ProfileCPU, ProfileHeap}, 30),
	}
}

func createRecord(t *testing.T, record Record) {
	t.Helper()
	if err := DefaultStore.Create(context.Background(), record); err != nil {
		t.Fatal(err)
	}
}

func chunkCount(t *testing.T, tenantID, id string) int {
	t.Helper()
	count, err := g.DB().GetCount(context.Background(),
		"SELECT COUNT(*) FROM shared.diagnostic_capture_chunk WHERE tenant_id=$1 AND capture_id=$2", tenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	return count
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

func TestStoreListsRecordsNewestFirstAndDeletesWithChunksPostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := newStoreTenant(t)
	var ids []string
	for range 3 {
		id := newID()
		ids = append(ids, id)
		createRecord(t, testRecord(tenantID, id, StatusCollecting, time.Now()))
	}
	records, err := DefaultStore.List(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 || records[0].ID != ids[2] || records[2].ID != ids[0] {
		t.Fatalf("records = %+v, want newest first", records)
	}
	if records[0].TenantID != tenantID || records[0].TargetName != "agent-a" || len(records[0].ProfileTypes) != 2 || records[0].Seconds != 30 {
		t.Fatalf("record fields were not stored: %+v", records[0])
	}
	other := newStoreTenant(t)
	if empty, err := DefaultStore.List(ctx, other); err != nil || len(empty) != 0 {
		t.Fatalf("another tenant lists %v, %v; want nothing", empty, err)
	}
	if _, err := DefaultStore.Load(ctx, other, ids[1]); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another tenant must not load the record, err=%v", err)
	}

	if err := DefaultStore.AppendChunk(ctx, tenantID, ids[1], 0, []byte("abc")); err != nil {
		t.Fatal(err)
	}
	if err := DefaultStore.Delete(ctx, tenantID, ids[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := DefaultStore.Load(ctx, tenantID, ids[1]); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted record load error = %v, want ErrNotFound", err)
	}
	if count := chunkCount(t, tenantID, ids[1]); count != 0 {
		t.Fatalf("deleting a record must delete its chunks, %d left", count)
	}
	if _, err := DefaultStore.Load(ctx, tenantID, "../1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a malformed ID must be not found, got %v", err)
	}
}

// 采集列表只返回最近的 MaxListed 条：有人用脚本反复发起采集时，列表不随记录数无限变长。
// 防的是列表一次把租户的全部采集读出来（列表不分页，数据只按 7 天清理）。
func TestStoreListReturnsOnlyTheNewestCapturesPostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := newStoreTenant(t)
	// 直接插入 MaxListed+1 条已完成的采集，第 n 条比第 n-1 条晚 1 秒；最早的那条不该出现在列表里。
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.diagnostic_capture
		(id, tenant_id, target_type, target_id, status, deadline, created_at, updated_at)
		SELECT $2::bigint + n, $1, 'agent', '77', 'done', now(), now() - make_interval(secs => $3 - n), now()
		  FROM generate_series(0, $3) AS n`, tenantID, snowflake.GenID(), MaxListed); err != nil {
		t.Fatal(err)
	}
	records, err := DefaultStore.List(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != MaxListed {
		t.Fatalf("listed %d captures, want the newest %d", len(records), MaxListed)
	}
	for index := 1; index < len(records); index++ {
		if records[index].CreatedAt.After(records[index-1].CreatedAt) {
			t.Fatalf("record %d is newer than the one before it, want newest first", index)
		}
	}
	value, err := g.DB().GetValue(ctx, "SELECT min(created_at) FROM shared.diagnostic_capture WHERE tenant_id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if earliest := value.Time(); !records[len(records)-1].CreatedAt.After(earliest) {
		t.Fatalf("the oldest capture (%s) is still listed, want it left out", earliest)
	}
}

func TestWriteBundleCompletesTheRecordAndEnforcesTheSizeLimitPostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := newStoreTenant(t)
	id := newID()
	createRecord(t, testRecord(tenantID, id, StatusCollecting, time.Now()))
	content := bytes.Repeat([]byte("p"), ChunkBytes+10)
	if err := DefaultStore.WriteBundle(ctx, tenantID, id, func(w io.Writer) error {
		_, err := w.Write(content)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	record, err := DefaultStore.Load(ctx, tenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	if record.Status != StatusDone || record.Size != int64(len(content)) || record.SHA256 != hex.EncodeToString(sum[:]) || record.FinishedAt == nil {
		t.Fatalf("record = %+v, want done with size and digest", record)
	}
	if count := chunkCount(t, tenantID, id); count != 2 {
		t.Fatalf("a bundle just over one chunk must be stored in 2 chunks, got %d", count)
	}
	if data, err := DefaultStore.ReadBundle(ctx, tenantID, id); err != nil || !bytes.Equal(data, content) {
		t.Fatalf("the stored bundle differs from what was written: %v", err)
	}

	oversized := newID()
	createRecord(t, testRecord(tenantID, oversized, StatusCollecting, time.Now()))
	err = DefaultStore.WriteBundle(ctx, tenantID, oversized, func(w io.Writer) error {
		_, err := w.Write(make([]byte, MaxFileBytes+1))
		return err
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("oversized profile error = %v, want ErrFileTooLarge", err)
	}
	if count := chunkCount(t, tenantID, oversized); count != 0 {
		t.Fatalf("an oversized profile must not be stored, %d chunks", count)
	}
}

func TestAgentUploadAcceptsChunksInOrderAndVerifiesTheDigestPostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := newStoreTenant(t)
	id := newID()
	createRecord(t, testRecord(tenantID, id, StatusCollecting, time.Now()))
	if err := DefaultStore.AppendChunk(ctx, tenantID, id, 1, []byte("late")); !errors.Is(err, ErrChunkOutOfOrder) {
		t.Fatalf("chunk 1 before chunk 0 error = %v, want ErrChunkOutOfOrder", err)
	}
	bundle := testBundle(t, map[string]string{"cpu.pb.gz": "cpu-profile", "heap.pb.gz": "heap-profile"})
	half := len(bundle) / 2
	for seq, chunk := range [][]byte{bundle[:half], bundle[half:]} {
		if err := DefaultStore.AppendChunk(ctx, tenantID, id, seq, chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := DefaultStore.AppendChunk(ctx, tenantID, id, 1, []byte("again")); !errors.Is(err, ErrChunkOutOfOrder) {
		t.Fatalf("repeated chunk error = %v, want ErrChunkOutOfOrder", err)
	}
	sum := sha256.Sum256(bundle)
	if err := DefaultStore.FinishUpload(ctx, tenantID, id, int64(len(bundle)), hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	if data, err := DefaultStore.ReadBundle(ctx, tenantID, id); err != nil || !bytes.Equal(data, bundle) {
		t.Fatalf("bundle differs from the uploaded chunks: %v", err)
	}
	if heap, err := DefaultStore.OpenProfile(ctx, tenantID, id, ProfileHeap); err != nil || string(heap) != "heap-profile" {
		t.Fatalf("heap entry = %q, %v", heap, err)
	}
	if _, err := DefaultStore.OpenProfile(ctx, tenantID, id, ProfileMutex); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing entry error = %v, want ErrNotFound", err)
	}
	if err := DefaultStore.AppendChunk(ctx, tenantID, id, 2, []byte("x")); !errors.Is(err, ErrChunkOutOfOrder) {
		t.Fatalf("chunk after completion error = %v, want ErrChunkOutOfOrder", err)
	}
}

func TestAgentUploadMustHoldExactlyTheSelectedProfilesPostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := newStoreTenant(t)
	for index, entries := range []map[string]string{
		{"cpu.pb.gz": "x"},
		{"cpu.pb.gz": "x", "heap.pb.gz": "y", "mutex.pb.gz": "z"},
		nil,
	} {
		id := newID()
		createRecord(t, testRecord(tenantID, id, StatusCollecting, time.Now()))
		data := []byte("not a zip")
		if entries != nil {
			data = testBundle(t, entries)
		}
		if err := DefaultStore.AppendChunk(ctx, tenantID, id, 0, data); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if err := DefaultStore.FinishUpload(ctx, tenantID, id, int64(len(data)), hex.EncodeToString(sum[:])); !errors.Is(err, ErrInvalidBundle) {
			t.Fatalf("bundle %d error = %v, want ErrInvalidBundle", index, err)
		}
		if count := chunkCount(t, tenantID, id); count != 0 {
			t.Fatalf("a rejected upload must not keep its chunks, %d left", count)
		}
	}
}

func TestAgentUploadRejectsAWrongDigestAndLateChunksPostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := newStoreTenant(t)
	id := newID()
	createRecord(t, testRecord(tenantID, id, StatusCollecting, time.Now()))
	if err := DefaultStore.AppendChunk(ctx, tenantID, id, 0, []byte("abc")); err != nil {
		t.Fatal(err)
	}
	if err := DefaultStore.FinishUpload(ctx, tenantID, id, 3, hex.EncodeToString(make([]byte, 32))); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("wrong digest error = %v, want ErrChecksumMismatch", err)
	}

	expired := newID()
	createRecord(t, testRecord(tenantID, expired, StatusCollecting, time.Now().Add(-time.Hour)))
	if err := DefaultStore.AppendChunk(ctx, tenantID, expired, 0, []byte("abc")); !errors.Is(err, ErrChunkOutOfOrder) {
		t.Fatalf("chunk past the deadline error = %v, want ErrChunkOutOfOrder", err)
	}
}

func TestFailKeepsFinishedRecordsAndRemovesPartialUploadsPostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := newStoreTenant(t)
	id := newID()
	createRecord(t, testRecord(tenantID, id, StatusCollecting, time.Now()))
	if err := DefaultStore.AppendChunk(ctx, tenantID, id, 0, []byte("abc")); err != nil {
		t.Fatal(err)
	}
	if err := DefaultStore.Fail(ctx, tenantID, id, i18n.M("diagnostics.error_too_large", i18n.Params{"limit": 32}), "boom"); err != nil {
		t.Fatal(err)
	}
	record, _ := DefaultStore.Load(ctx, tenantID, id)
	if record.Status != StatusFailed || record.ErrorKey != "diagnostics.error_too_large" || record.ErrorText != "boom" ||
		record.ErrorParams["limit"] == nil {
		t.Fatalf("record = %+v, want failed with the reason and its parameters", record)
	}
	if count := chunkCount(t, tenantID, id); count != 0 {
		t.Fatalf("partial upload must be removed, %d chunks left", count)
	}

	done := newID()
	createRecord(t, testRecord(tenantID, done, StatusDone, time.Now()))
	if err := DefaultStore.Fail(ctx, tenantID, done, i18n.M("diagnostics.error_collect_failed"), ""); err != nil {
		t.Fatal(err)
	}
	if record, _ := DefaultStore.Load(ctx, tenantID, done); record.Status != StatusDone {
		t.Fatalf("finished record status = %s, want done", record.Status)
	}
}

// 清理按创建时间删除超过保留期的采集和它们的分片，不动保留期内的。
func TestCleanupRemovesCapturesOlderThanTheRetentionPostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := newStoreTenant(t)
	oldID, recentID := newID(), newID()
	createRecord(t, testRecord(tenantID, oldID, StatusCollecting, time.Now()))
	createRecord(t, testRecord(tenantID, recentID, StatusDone, time.Now()))
	if err := DefaultStore.AppendChunk(ctx, tenantID, oldID, 0, []byte("abc")); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-Retention - time.Hour)
	if _, err := g.DB().Exec(ctx, "UPDATE shared.diagnostic_capture SET created_at=$1 WHERE tenant_id=$2 AND id=$3", old, tenantID, oldID); err != nil {
		t.Fatal(err)
	}
	removed, err := DefaultStore.cleanupBatch(ctx, tenantID, gtime.New(time.Now().Add(-Retention)))
	if err != nil || removed != 1 {
		t.Fatalf("cleanup removed %d, %v; want 1 capture", removed, err)
	}
	if _, err := DefaultStore.Load(ctx, tenantID, oldID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the expired capture must be gone, err=%v", err)
	}
	if count := chunkCount(t, tenantID, oldID); count != 0 {
		t.Fatalf("the expired capture's chunks must be gone, %d left", count)
	}
	if _, err := DefaultStore.Load(ctx, tenantID, recentID); err != nil {
		t.Fatalf("a capture within the retention must stay, err=%v", err)
	}
}
