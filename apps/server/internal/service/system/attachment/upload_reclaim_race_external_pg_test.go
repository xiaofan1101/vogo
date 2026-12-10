package attachment_test

import (
	"context"
	"os"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	systemattachment "vogo/internal/service/system/attachment"
)

// reclaimUploadRecord 把上传中的记录推到等待期（6 小时）之前，运行删除队列，模拟清理任务把它当作中断的上传领走并删除对象。
func reclaimUploadRecord(t *testing.T, queueID int64) {
	t.Helper()
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_attachment_delete_queue SET created_at=NOW()-INTERVAL '7 hours' WHERE id=$1", queueID); err != nil {
		t.Fatal(err)
	}
	if err := systemattachment.Attachment().ProcessDeleteQueue(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// uploadQueueRows 读出租户的全部删除队列记录。
func uploadQueueRows(t *testing.T, tenantID string) gdb.Result {
	t.Helper()
	rows, err := g.DB().GetAll(context.Background(), `SELECT id,attachment_id,status,path FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1 ORDER BY created_at,id`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func countTenantAttachments(t *testing.T, tenantID string) int {
	t.Helper()
	count, err := g.DB().GetValue(context.Background(), "SELECT COUNT(*) FROM shared.sys_attachment WHERE tenant_id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return count.Int()
}

// assertReclaimedUploadCleanedUp 核对被回收的上传：登记时报上传已被中断、没有登记附件；写出的对象有一条待删除记录；删除队列
// 处理后文件不在了，全部记录已完成、不关联附件，按保留期删除；每一步孤儿巡检都报不出孤儿。
func assertReclaimedUploadCleanedUp(t *testing.T, tenantID, path string, result uploadResult) {
	t.Helper()
	if message, ok := inputerror.Message(result.err); !ok || message.Key != "upload.reclaimed" || result.id != 0 {
		t.Fatalf("an upload whose record was reclaimed must not be registered, got id=%d err=%v", result.id, result.err)
	}
	pending := 0
	for _, row := range uploadQueueRows(t, tenantID) {
		if row["status"].String() == "pending" && row["path"].String() == path && row["attachment_id"].Int64() == 0 {
			pending++
		}
	}
	if pending != 1 {
		t.Fatalf("the object written by the reclaimed upload must be queued for deletion, got %v", uploadQueueRows(t, tenantID).List())
	}
	assertNoTenantOrphans(t, tenantID, "requeued")

	if err := systemattachment.Attachment().ProcessDeleteQueue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fileExists(path) {
		t.Fatal("no file may stay in storage without an attachment or a pending deletion")
	}
	for _, row := range uploadQueueRows(t, tenantID) {
		assertUploadQueueRow(t, "cleaned", row, systemattachment.AttachmentQueueStatusDone, 0)
	}
	if count := countTenantAttachments(t, tenantID); count != 0 {
		t.Fatalf("the reclaimed upload must not register an attachment, got %d", count)
	}
	assertNoTenantOrphans(t, tenantID, "cleaned")
	assertQueueRetentionDeletes(t, tenantID)
}

// 回收先于写完：上传在等待期快结束时才写出文件，清理任务已先把上传中的记录领走、删了个空（文件还没写出）。修复前上传随后写完的
// 文件因为「记录已被领走、不再申请补偿」而没有附件记录也没有待删除记录，永远留在存储里；现在登记时发现记录已被领走，就为写出的
// 文件另登记一条待删除记录，删除队列把它删掉。
func TestUploadReclaimedBeforeItFinishesWritingLeavesNoFilePostgres(t *testing.T) {
	tenantID, ctx := newUploadQueueTenant(t)
	upload := startBlockedUpload(t, ctx, "id,name\n1,a\n")
	row := uploadQueueRow(t, tenantID)
	path := row["path"].String()

	reclaimUploadRecord(t, row["id"].Int64())
	assertUploadQueueRow(t, "reclaimed", uploadQueueRow(t, tenantID), systemattachment.AttachmentQueueStatusDone, 0)
	if fileExists(path) {
		t.Fatal("nothing was written before the reclaim")
	}

	result := upload.finish(t, true)
	if !fileExists(path) {
		t.Fatal("the upload must have written its file after the reclaim")
	}
	assertReclaimedUploadCleanedUp(t, tenantID, path, result)
}

// 写完先于回收：文件已全部写进存储、还没登记附件时，清理任务把上传中的记录领走并删掉文件；上传随后登记时发现记录已被领走，
// 同样另登记一条待删除记录（删已经不在的文件是空操作）。登记先于回收时附件照常保留：记录已完成，清理任务不再领走它。
func TestUploadWrittenBeforeTheReclaimLeavesNoFilePostgres(t *testing.T) {
	t.Run("reclaimed before registration", func(t *testing.T) {
		tenantID, ctx := newUploadQueueTenant(t)
		content := "id,name\n1,a\n"
		upload := startPausedUpload(t, ctx, content, true)
		row := uploadQueueRow(t, tenantID)
		path := row["path"].String()
		if written, err := os.ReadFile(path); err != nil || string(written) != content {
			t.Fatalf("the whole file must be in storage before the reclaim, got %q (%v)", written, err)
		}

		reclaimUploadRecord(t, row["id"].Int64())
		assertUploadQueueRow(t, "reclaimed", uploadQueueRow(t, tenantID), systemattachment.AttachmentQueueStatusDone, 0)
		if fileExists(path) {
			t.Fatal("the reclaim must delete the written file")
		}

		assertReclaimedUploadCleanedUp(t, tenantID, path, upload.finish(t, true))
	})
	t.Run("registered before the reclaim", func(t *testing.T) {
		tenantID, ctx := newUploadQueueTenant(t)
		upload := startPausedUpload(t, ctx, "id,name\n1,a\n", true)
		result := upload.finish(t, true)
		if result.err != nil || result.id == 0 {
			t.Fatalf("the upload must be registered, got id=%d err=%v", result.id, result.err)
		}
		row := uploadQueueRow(t, tenantID)
		path := row["path"].String()

		reclaimUploadRecord(t, row["id"].Int64())
		assertUploadQueueRow(t, "registered", uploadQueueRow(t, tenantID), systemattachment.AttachmentQueueStatusDone, result.id)
		if !fileExists(path) || countTenantAttachments(t, tenantID) != 1 {
			t.Fatal("a registered attachment must keep its file after the reclaim window")
		}
		assertNoTenantOrphans(t, tenantID, "registered")
	})
}
