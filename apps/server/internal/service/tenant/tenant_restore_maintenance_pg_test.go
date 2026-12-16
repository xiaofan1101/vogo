package tenant

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/test/pgtest"
)

// restoreBackupAndWait 发起恢复回原租户，再把排队的恢复做完（测试不起后台任务）：返回发起时或执行时的报错。
func restoreBackupAndWait(ctx context.Context, backupID string) (*model.TenantBackupRestoreOutput, error) {
	output, err := tenantbackup.TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backupID})
	if err != nil {
		return nil, err
	}
	return output, tenantbackup.TenantBackup().ProcessRestores(context.Background())
}

// cleanupRestoreTasks 测试结束删掉租户的恢复任务和维护状态。
func cleanupRestoreTasks(t *testing.T, tenantID string) {
	t.Cleanup(func() {
		for _, table := range []string{"tenant_restore", "tenant_maintenance"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM public."+table+" WHERE tenant_id=$1", tenantID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
}

// 恢复回原租户是后台任务：租户先手动设了维护，接口只登记任务、立即返回（平台租户列表能看到有任务在跑）；后台任务写回数据后
// 记下成功，并在平台租户的操作日志里记一条恢复完成。维护是平台手动设的，恢复做完后仍然保持，由平台确认后再解除。
func TestTenantRestoreRunsInTheBackgroundAndKeepsTheMaintenancePostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "rmnt")
	cleanupRestoreTasks(t, tenantID)
	backup, err := exportTenantBackupNow(ctx, tenantID, "后台恢复测试")
	if err != nil {
		t.Fatal(err)
	}

	queued, err := tenantbackup.TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	if queued.Status != "queued" || queued.TenantId != tenantID {
		t.Fatalf("the restore must only be queued, got %+v", queued)
	}
	if item, _ := listedTenant(t, ctx, tenantID); !item.Maintenance || !item.TaskRunning {
		t.Fatalf("the tenant list must show the maintenance and the running task, got %+v", item)
	}

	if err := tenantbackup.TenantBackup().ProcessRestores(context.Background()); err != nil {
		t.Fatal(err)
	}
	status, err := g.DB().GetOne(ctx, "SELECT status, attempts, renamed_admins::text AS renamed FROM public.tenant_restore WHERE id=$1", queued.Id)
	if err != nil {
		t.Fatal(err)
	}
	if status["status"].String() != "success" || status["attempts"].Int() != 1 || status["renamed"].String() != "[]" {
		t.Fatalf("the background restore must succeed, got %v", status.Map())
	}
	if item, _ := listedTenant(t, ctx, tenantID); !item.Maintenance || item.TaskRunning {
		t.Fatalf("the manual maintenance must stay after the restore, got %+v", item)
	}
	logged, err := g.DB().GetValue(ctx, `SELECT COUNT(*) FROM shared.sys_log WHERE tenant_id='default' AND target_type='tenant_backup'
		AND request_body LIKE $1`, "%"+queued.Id+"%")
	if err != nil {
		t.Fatal(err)
	}
	if logged.Int() != 1 {
		t.Fatalf("finishing the restore must be recorded once in the platform operation log, got %d", logged.Int())
	}
}

// 执行恢复的 Server 中途退出：任务留在 running、维护保持；租约过期后别的 Server 接手从头做完，维护仍然保持。
func TestInterruptedTenantRestoreIsTakenOverPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "rtko")
	cleanupRestoreTasks(t, tenantID)
	backup, err := exportTenantBackupNow(ctx, tenantID, "接手测试")
	if err != nil {
		t.Fatal(err)
	}
	queued, err := tenantbackup.TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	// 第一次执行的 Server 领到后退出：写回事务回滚，任务留在 running，租约已过期。
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant_restore SET status='running', attempts=1, lease_token='gone',
		lease_until=NOW() - INTERVAL '1 second', started_at=NOW() WHERE id=$1`, queued.Id); err != nil {
		t.Fatal(err)
	}
	if yes, err := tenancy.InMaintenance(ctx, tenantID); err != nil || !yes {
		t.Fatalf("the tenant must stay in maintenance while the interrupted restore waits to be taken over, got %v err=%v", yes, err)
	}
	if err := tenantbackup.TenantBackup().ProcessRestores(context.Background()); err != nil {
		t.Fatal(err)
	}
	row, err := g.DB().GetOne(ctx, "SELECT status, attempts, lease_token FROM public.tenant_restore WHERE id=$1", queued.Id)
	if err != nil {
		t.Fatal(err)
	}
	if row["status"].String() != "success" || row["attempts"].Int() != 2 || strings.TrimSpace(row["lease_token"].String()) != "" {
		t.Fatalf("another server must take the interrupted restore over and finish it, got %v", row.Map())
	}
	if yes, err := tenancy.InMaintenance(ctx, tenantID); err != nil || !yes {
		t.Fatalf("the manual maintenance must stay after the taken-over restore succeeds, got %v err=%v", yes, err)
	}
}
