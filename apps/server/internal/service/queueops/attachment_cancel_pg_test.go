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

// 到期导出这类系统生成的文件不进回收站：撤回它的永久删除会让文件进入回收站、被恢复后在文件管理下载，
// 绕过「导出文件只由提交人下载」和字段权限，所以不能取消。
func TestSystemGeneratedPurgeCannotBeCancelledPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()})
	attachmentID := utility.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_attachment (id, tenant_id, name, url, deleted_at, deleted_by) VALUES ($1, $2, 'users.csv', 'u', NOW(), 0)`, attachmentID, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_attachment WHERE id=$1", attachmentID)
	})
	pending := insertAttachmentQueueItem(t, tenantID, attachmentID, "pending", "")
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_attachment_delete_queue SET purge_requested=TRUE WHERE id=$1", pending); err != nil {
		t.Fatal(err)
	}
	if err := QueueOps().Cancel(ctx, QueueAttachment, pending); err == nil {
		t.Fatal("the purge of a system-generated file must not be withdrawn")
	}
	row, err := g.DB().GetOne(context.Background(), "SELECT status, purge_requested FROM shared.sys_attachment_delete_queue WHERE id=$1", pending)
	if err != nil {
		t.Fatal(err)
	}
	if row["status"].String() != "pending" || !row["purge_requested"].Bool() {
		t.Fatalf("a rejected cancellation must keep the purge pending, got %v", row.Map())
	}
}
