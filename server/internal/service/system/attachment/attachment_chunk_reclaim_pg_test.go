package attachment

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/model/do"
)

// 大文件合并同样会在补偿记录被领走后才写成最终文件：合并写最终文件前，清理任务已把超过等待期的补偿记录领走、删了个空，
// 合并随后写成最终文件就停了（服务器停顿或退出），由新的合并接手。接手时发现补偿记录已被领走，合并作废，同时为最终文件另登记
// 一条待删除记录；修复前这个文件没有附件记录也没有待删除记录，永远留在存储里。
func TestChunkMergeReclaimedBeforeTheFinalFileIsWrittenLeavesNoFilePostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	merges := &capturedMerges{}
	service := chunkTestService(nil, nil)
	service.runChunkMerge = merges.run
	content := chunkTestFile()
	state, err := service.StartChunkUpload(ctx, chunkStartInput("reclaimed.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	uploadChunks(t, ctx, service, state.UploadID, content, 0, 1, 2)
	if _, err := service.CompleteChunkUpload(ctx, state.UploadID); err != nil {
		t.Fatal(err)
	}
	row := loadChunkRow(t, tenantId, state.UploadID)
	locator := mustLocator(t, row)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1 AND path=$2", tenantId, locator.Path); err != nil {
			t.Errorf("clean up the reclaimed merge records: %v", err)
		}
	})

	// 原来的合并登记了补偿记录，写最终文件前补偿记录超过等待期被清理任务领走。
	queueId, err := ensureChunkMergeQueue(ctx, row, locator)
	if err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, "UPDATE shared.sys_attachment_delete_queue SET created_at=NOW()-INTERVAL '7 hours' WHERE id=$1", queueId)
	if err := service.ProcessDeleteQueue(context.Background()); err != nil {
		t.Fatal(err)
	}
	// 原来的合并随后写成最终文件，然后停了。
	writeTestFile(t, locator.Path, string(content))

	merges.take(t, 0)()
	if failed := loadChunkRow(t, tenantId, state.UploadID); failed.Status != chunkUploadStatusFailed {
		t.Fatalf("a merge whose record was reclaimed must fail, got status=%s", failed.Status)
	}
	var pending int
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		pending, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentDeleteQueue{TenantId: tenantId, Path: locator.Path, Status: attachmentQueueStatusPending, AttachmentId: 0}).Count()
		return err
	}); err != nil || pending != 1 {
		t.Fatalf("the final file of the reclaimed merge must be queued for deletion, pending=%d err=%v", pending, err)
	}

	if err := service.ProcessDeleteQueue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fileExists(locator.Path) {
		t.Fatal("no file may stay in storage without an attachment or a pending deletion")
	}
	if count, err := countAttachments(ctx, tenantId, row.AttachmentId); err != nil || count != 0 {
		t.Fatalf("the reclaimed merge must not register an attachment, count=%d err=%v", count, err)
	}
}
