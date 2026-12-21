package exporttask

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 测试租户的分区随 pgtest.NewTenant 清理，所有任务准备和状态查询都在这个租户的事务里执行。
func TestExportTaskActionsAreOwnerScopedPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ct := bizfixture.CommittedTenant{ID: tenantID}
	insertTask := func(ownerID int64, status string) int64 {
		t.Helper()
		id := snowflake.GenID()
		ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
			return pgmodel.RequireOne(dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: id, TenantId: tenantID, ExportType: "user", Status: status, CreatedBy: ownerID}).Insert())
		})
		return id
	}
	taskStatus := func(id int64) string {
		t.Helper()
		var task struct{ Status string }
		ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
			return dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{TenantId: tenantID, Id: id}).Fields("status").Scan(&task)
		})
		return task.Status
	}
	owner, other := snowflake.GenID(), snowflake.GenID()
	ownerCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: owner})
	otherCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: other})

	queued := insertTask(owner, "queued")
	if err := New().BatchCancel(ownerCtx, []int64{queued, snowflake.GenID()}, false); err == nil || taskStatus(queued) != "queued" {
		t.Fatal("an invalid second task must roll back cancellation of the first")
	}
	if err := New().BatchCancel(otherCtx, []int64{queued}, false); err == nil || taskStatus(queued) != "queued" {
		t.Fatal("a user must not cancel another user's export task")
	}
	if err := New().BatchCancel(ownerCtx, []int64{queued}, false); err != nil || taskStatus(queued) != "cancelled" {
		t.Fatalf("the owner must cancel the export task: %v", err)
	}

	failed := insertTask(owner, "failed")
	if err := New().Retry(otherCtx, failed, 1); err == nil || taskStatus(failed) != "failed" {
		t.Fatal("a user must not retry another user's export task")
	}
}
