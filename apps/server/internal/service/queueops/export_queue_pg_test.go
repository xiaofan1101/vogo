package queueops

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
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

// 批量入口即使只选了一条也不能取消已开始的导出，失败时前面的任务保留在队列中。
func TestBatchCancelQueuedExportsPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	owner := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: owner})
	insert := func(status string, user int64) int64 {
		id := snowflake.GenID()
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_export_task (id,tenant_id,export_type,status,created_by) VALUES ($1,$2,'user',$3,$4)`, id, tenant, status, user); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = g.DB().Exec(ctx, "DELETE FROM shared.sys_export_task WHERE id=$1", id) })
		return id
	}
	first, second, running, other := insert("queued", owner), insert("queued", owner), insert("running", owner), insert("queued", snowflake.GenID())
	check := func(id int64, want string) {
		t.Helper()
		value, err := g.DB().GetValue(ctx, "SELECT status FROM shared.sys_export_task WHERE id=$1", id)
		if err != nil || value.String() != want {
			t.Fatalf("task %d should be %s, got %v, %v", id, want, value, err)
		}
	}
	for _, ids := range [][]int64{{running}, {first, running}, {first, other}} {
		if err := QueueOps().Cancel(ctx, QueueExport, ids, len(ids) == 1); err == nil {
			t.Fatalf("unexpectedly cancelled %v", ids)
		}
		check(first, "queued")
		check(running, "running")
		check(other, "queued")
	}
	if err := QueueOps().Cancel(ctx, QueueExport, []int64{second, first, first}, true); err != nil {
		t.Fatal(err)
	}
	check(first, "cancelled")
	check(second, "cancelled")
	if err := QueueOps().Cancel(ctx, QueueExport, []int64{running}, false); err != nil {
		t.Fatal(err)
	}
	check(running, "cancelled")
}
