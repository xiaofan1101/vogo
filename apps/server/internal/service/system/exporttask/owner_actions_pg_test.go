package exporttask

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// insertExportTask 直接写入一条导出任务，模拟某个用户创建的任务。
func insertExportTask(t *testing.T, tenantID string, ownerID int64, status string) int64 {
	t.Helper()
	id := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(),
		`INSERT INTO shared.sys_export_task (id, tenant_id, export_type, status, created_by) VALUES ($1, $2, 'user', $3, $4)`,
		id, tenantID, status, ownerID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE id=$1", id); err != nil {
			t.Errorf("cleanup export task: %v", err)
		}
	})
	return id
}

func taskStatus(t *testing.T, id int64) string {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT status FROM shared.sys_export_task WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	return value.String()
}

func TestExportTaskActionsAreOwnerScopedPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	owner, other := snowflake.GenID(), snowflake.GenID()
	ownerCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: owner})
	otherCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: other})

	queued := insertExportTask(t, tenantID, owner, "queued")
	if err := ExportTask().BatchCancel(ownerCtx, []int64{queued, snowflake.GenID()}, false); err == nil || taskStatus(t, queued) != "queued" {
		t.Fatal("an invalid second task must roll back cancellation of the first")
	}
	if err := ExportTask().BatchCancel(otherCtx, []int64{queued}, false); err == nil || taskStatus(t, queued) != "queued" {
		t.Fatal("a user must not cancel another user's export task")
	}
	if err := ExportTask().BatchCancel(ownerCtx, []int64{queued}, false); err != nil || taskStatus(t, queued) != "cancelled" {
		t.Fatalf("the owner must cancel the export task: %v", err)
	}

	failed := insertExportTask(t, tenantID, owner, "failed")
	if err := ExportTask().Retry(otherCtx, failed, 1); err == nil || taskStatus(t, failed) != "failed" {
		t.Fatal("a user must not retry another user's export task")
	}
}
