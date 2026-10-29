package queueops

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// 取消待处理的永久删除：撤回永久删除申请，文件留在回收站且可以恢复；处理中的清理不能取消。
func TestCancellingAPurgeKeepsTheFileRestorablePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()})
	pending := insertAttachmentQueueItem(t, tenantID, utility.GenID(), "pending", "")
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_attachment_delete_queue SET purge_requested=TRUE WHERE id=$1", pending); err != nil {
		t.Fatal(err)
	}
	if err := QueueOps().Cancel(ctx, QueueAttachment, pending); err != nil {
		t.Fatal(err)
	}
	row, err := g.DB().GetOne(context.Background(), "SELECT status, purge_requested FROM shared.sys_attachment_delete_queue WHERE id=$1", pending)
	if err != nil {
		t.Fatal(err)
	}
	if row["status"].String() != "done" || row["purge_requested"].Bool() {
		t.Fatalf("a cancelled purge must withdraw the request and keep the file restorable, got %v", row.Map())
	}

	processing := insertAttachmentQueueItem(t, tenantID, utility.GenID(), "processing", "")
	if err := QueueOps().Cancel(ctx, QueueAttachment, processing); err == nil {
		t.Fatal("a cleanup already being processed must not be cancelled")
	}
	if got := attachmentQueueStatus(t, processing); got != "processing" {
		t.Fatalf("a rejected cancellation must not change the item, got %s", got)
	}
}
