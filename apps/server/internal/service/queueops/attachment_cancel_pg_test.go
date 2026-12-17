package queueops

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// insertAttachmentRecord 写入一条附件元数据；owner 非空时表示由他上传并删除、在回收站中。
func insertAttachmentRecord(t *testing.T, tenantID string, owner *int64) int64 {
	t.Helper()
	id := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, created_by, deleted_at, deleted_by)
		VALUES ($1, $2, 'a.png', 'u', 1, $3, CASE WHEN $3::bigint IS NULL THEN NULL ELSE NOW() END, $3)`, id, tenantID, owner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_attachment WHERE id=$1", id)
	})
	return id
}

// insertAdminUser 写入一个没有角色的后台账号，撤回、重试永久删除时按「仅本人」判断附件数据范围。
func insertAdminUser(t *testing.T, tenantID string) int64 {
	t.Helper()
	id := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, status)
		VALUES ($1, $2, $3, 'unusable-test-hash', '队列操作人', 1)`, id, tenantID, fmt.Sprintf("queue_actor_%d", id)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.admin_user WHERE id=$1", id)
	})
	return id
}

// 取消待处理的永久删除：撤回永久删除申请，文件留在回收站且可以恢复；处理中的清理不能取消。
func TestCancellingAPurgeKeepsTheFileRestorablePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	actor := insertAdminUser(t, tenantID)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: actor})
	pending := insertAttachmentQueueItem(t, tenantID, insertAttachmentRecord(t, tenantID, &actor), "pending", "")
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_attachment_delete_queue SET purge_requested=TRUE WHERE id=$1", pending); err != nil {
		t.Fatal(err)
	}
	if err := QueueOps().Cancel(ctx, QueueAttachment, []int64{pending}, false); err != nil {
		t.Fatal(err)
	}
	row, err := g.DB().GetOne(context.Background(), "SELECT status, purge_requested FROM shared.sys_attachment_delete_queue WHERE id=$1", pending)
	if err != nil {
		t.Fatal(err)
	}
	if row["status"].String() != "done" || row["purge_requested"].Bool() {
		t.Fatalf("a cancelled purge must withdraw the request and keep the file restorable, got %v", row.Map())
	}

	processing := insertAttachmentQueueItem(t, tenantID, insertAttachmentRecord(t, tenantID, &actor), "processing", "")
	if err := QueueOps().Cancel(ctx, QueueAttachment, []int64{processing}, false); err == nil {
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
	actor := insertAdminUser(t, tenantID)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: actor})
	attachmentID := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_attachment (id, tenant_id, name, url, created_by, deleted_at, deleted_by) VALUES ($1, $2, 'users.csv', 'u', $3, NOW(), 0)`, attachmentID, tenantID, actor); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_attachment WHERE id=$1", attachmentID)
	})
	pending := insertAttachmentQueueItem(t, tenantID, attachmentID, "pending", "")
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_attachment_delete_queue SET purge_requested=TRUE WHERE id=$1", pending); err != nil {
		t.Fatal(err)
	}
	if err := QueueOps().Cancel(ctx, QueueAttachment, []int64{pending}, false); err == nil || !strings.Contains(err.Error(), "系统生成的文件到期清理不能撤回") {
		t.Fatalf("the purge of a system-generated file must not be withdrawn, got %v", err)
	}
	list, err := QueueOps().List(ctx, &model.QueueListInput{Queue: QueueAttachment, Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Items {
		if item.Id == pending && item.CanCancel {
			t.Fatalf("the purge of a system-generated file must not offer cancellation: %+v", item)
		}
	}
	row, err := g.DB().GetOne(context.Background(), "SELECT status, purge_requested FROM shared.sys_attachment_delete_queue WHERE id=$1", pending)
	if err != nil {
		t.Fatal(err)
	}
	if row["status"].String() != "pending" || !row["purge_requested"].Bool() {
		t.Fatalf("a rejected cancellation must keep the purge pending, got %v", row.Map())
	}
}

// 永久删除申请之外的清理针对的都是无附件记录指向的对象（上传登记失败的残留、替换后的旧内容），不计存储配额；
// 撤销会留下绕过配额的孤儿对象，所以不能撤销，列表也不显示撤销按钮。
func TestOrphanObjectCleanupCannotBeCancelledPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	actor := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: actor})

	leftover := insertAttachmentQueueItem(t, tenantID, snowflake.GenID(), "pending", "upload failed")
	replaced := insertAttachmentQueueItem(t, tenantID, insertAttachmentRecord(t, tenantID, nil), "pending", "")
	for name, id := range map[string]int64{"upload leftover": leftover, "replaced content": replaced} {
		err := QueueOps().Cancel(ctx, QueueAttachment, []int64{id}, false)
		if err == nil || !strings.Contains(err.Error(), "无主文件的清理不能撤销") {
			t.Fatalf("%s: the cleanup of an orphan object must not be cancelled, got %v", name, err)
		}
		if got := attachmentQueueStatus(t, id); got != "pending" {
			t.Fatalf("%s: a rejected cancellation must keep the cleanup pending, got %s", name, got)
		}
	}
	list, err := QueueOps().List(ctx, &model.QueueListInput{Queue: QueueAttachment, Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Items {
		if (item.Id == leftover || item.Id == replaced) && item.CanCancel {
			t.Fatalf("an orphan object cleanup must not offer cancellation: %+v", item)
		}
	}
}
