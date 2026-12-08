package queueops

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/model"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

func TestExportQueueShowsOnlyOwnTasksPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	owner, other := snowflake.GenID(), snowflake.GenID()
	for _, createdBy := range []int64{owner, other} {
		id := snowflake.GenID()
		if _, err := g.DB().Exec(context.Background(),
			`INSERT INTO shared.sys_export_task (id, tenant_id, export_type, status, created_by) VALUES ($1, $2, 'user', 'failed', $3)`,
			id, tenantID, createdBy); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE id=$1", id) })
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: owner})

	list, err := QueueOps().List(ctx, &model.QueueListInput{Queue: QueueExport, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("export queue must list only the current user's tasks, got total=%d items=%d", list.Total, len(list.Items))
	}
	stats, err := QueueOps().queueStats(ctx, QueueExport)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Total != 1 || stats.Failed != 1 {
		t.Fatalf("export queue overview must count only the current user's tasks, got %+v", stats)
	}
}

// 重试一条几天前失败的记录后，积压时长从重试时算起，不按最初的创建时间。
func TestQueueBacklogCountsFromRetryPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	id := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(),
		`INSERT INTO shared.sys_attachment_delete_queue (id, tenant_id, attachment_id, driver, path, url, status, created_at, queued_at) VALUES ($1, $2, 1, 'local', 'p', 'u', 'failed', NOW() - INTERVAL '3 days', NOW() - INTERVAL '3 days')`,
		id, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_attachment_delete_queue WHERE id=$1", id)
	})
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})

	if err := QueueOps().Retry(ctx, QueueAttachment, []int64{id}, 1); err != nil {
		t.Fatal(err)
	}
	stats, err := QueueOps().queueStats(ctx, QueueAttachment)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Pending != 1 || stats.OldestPendingSeconds > 60 {
		t.Fatalf("a retried item must count as waiting since the retry, got %+v", stats)
	}
}
