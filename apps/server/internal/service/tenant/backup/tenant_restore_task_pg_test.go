package backup

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 旧执行者不能延长新执行者的租约。当前执行者即使错过心跳，在任务未被接手前仍能续约。
func TestTenantRestoreLeaseRenewalRequiresCurrentOwnerPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		run := tenantRestoreRun{id: fmt.Sprint(snowflake.GenID()), lease: "current"}
		_, err := pgmodel.PublicTX(ctx, tx, dao.TenantRestore).Data(do.TenantRestore{
			Id: run.id, TenantId: consts.DefaultTenantId, BackupId: fmt.Sprint(snowflake.GenID()),
			Status: tenantRestoreRunning, LeaseToken: run.lease, LeaseUntil: gtime.New(time.Now().Add(-time.Hour)),
		}).Insert()
		if err != nil {
			return err
		}
		stale := run
		stale.lease = "previous"
		for _, owner := range []tenantRestoreRun{stale, run} {
			renewed, err := renewTenantRestoreLease(ctx, owner)
			if err != nil {
				return err
			}
			active, err := tx.GetValue(`SELECT lease_until > clock_timestamp() FROM public.tenant_restore
				WHERE id=$1 AND status='running' AND lease_token=$2`, run.id, run.lease)
			if err != nil {
				return err
			}
			want := owner.lease == run.lease
			if active == nil || active.IsNil() || renewed != want || active.Bool() != want {
				return fmt.Errorf("restore lease renewed=%v active=%v, want both %v", renewed, active, want)
			}
		}
		return nil
	})
}

// restoreTaskState 读出恢复任务的状态、次数和原因，以及租户现在是否单独设了维护（是时为 manual，否则为空）。
func restoreTaskState(t *testing.T, restoreID, tenantID string) (status string, attempts int, reason, maintenance string) {
	t.Helper()
	ctx := context.Background()
	row, err := g.DB().GetOne(ctx, "SELECT status, attempts, error FROM public.tenant_restore WHERE id=$1", restoreID)
	if err != nil {
		t.Fatal(err)
	}
	maintained, err := g.DB().GetValue(ctx, "SELECT EXISTS (SELECT 1 FROM public.tenant_maintenance WHERE tenant_id=$1)", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if maintained.Bool() {
		maintenance = "manual"
	}
	return row["status"].String(), row["attempts"].Int(), row["error"].String(), maintenance
}

func backupPath(t *testing.T, backupID string) string {
	t.Helper()
	path, err := g.DB().GetValue(context.Background(), "SELECT path FROM public.tenant_backup_record WHERE id=$1", backupID)
	if err != nil {
		t.Fatal(err)
	}
	return path.String()
}

// 备份、恢复都要先手动设维护，同一租户同时只能有一个备份、归档或恢复：没设维护时发起恢复报 backup.requires_maintenance；
// 恢复排队时再发起恢复、恢复会员资料、人工备份都报 backup.tenant_task_in_progress，也不能解除维护；别的租户不受影响。
func TestTenantTasksNeedMaintenanceAndAreMutuallyExclusivePostgres(t *testing.T) {
	tenantID, otherTenant := newMemberRestoreTenant(t), newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	backup, err := exportBackupNow(ctx, tenantID, "互斥测试")
	if err != nil {
		t.Fatal(err)
	}
	otherBackup, err := exportBackupNow(ctx, otherTenant, "互斥测试")
	if err != nil {
		t.Fatal(err)
	}
	if err := TenantBackup().SetManualMaintenance(ctx, tenantID, false); err != nil {
		t.Fatal(err)
	}
	_, err = TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if e := bizfixture.ExpectClientError(err, tenantRequiresMaintenanceKey); e != nil {
		t.Fatalf("a restore without maintenance: %v", e)
	}
	if err := TenantBackup().SetManualMaintenance(ctx, tenantID, true); err != nil {
		t.Fatal(err)
	}

	restore, err := TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	if restore.Status != tenantRestoreQueued || restore.TenantId != tenantID || restore.Id == "" {
		t.Fatalf("the restore must only be queued, got %+v", restore)
	}
	attempts := map[string]func() error{
		"a second restore": func() error {
			_, err := TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
			return err
		},
		"a member profile restore": func() error {
			_, err := TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeChanged})
			return err
		},
		"a manual backup": func() error {
			_, err := TenantBackup().Export(ctx, &model.TenantBackupExportInput{TenantId: tenantID})
			return err
		},
		"leaving maintenance": func() error { return TenantBackup().SetManualMaintenance(ctx, tenantID, false) },
	}
	for name, attempt := range attempts {
		if e := bizfixture.ExpectClientError(attempt(), tenantTaskInProgressKey); e != nil {
			t.Fatalf("%s while a restore is queued: %v", name, e)
		}
	}
	if _, err := TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: otherBackup.Id, Scope: memberRestoreScopeChanged}); err != nil {
		t.Fatalf("another tenant must not be affected: %v", err)
	}
}

// 恢复失败：备份文件在排队之后不在了（再试也不会成功）时直接失败；读备份出错这类报错按 10 秒、30 秒重试，第 3 次仍失败时失败。
// 维护是平台手动设的，失败后也保持。原因存编码，列表按查看人的语言显示。
func TestFailedTenantRestoreKeepsTheManualMaintenancePostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	backup, err := exportBackupNow(ctx, tenantID, "失败测试")
	if err != nil {
		t.Fatal(err)
	}
	path := backupPath(t, backup.Id)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// 备份文件读不出来（换成同名目录，读的时候系统报错）：不是文件内容的问题，不是给人看的报错，重试。
	restore, err := TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(path)
		_ = os.WriteFile(path, raw, 0o600)
	})
	if err := TenantBackup().ProcessRestores(context.Background()); err == nil {
		t.Fatal("a broken backup file must fail the attempt")
	}
	status, attempts, reason, maintenance := restoreTaskState(t, restore.Id, tenantID)
	if status != tenantRestoreQueued || attempts != 1 || reason == "" || maintenance != "manual" {
		t.Fatalf("a retryable failure must queue a retry and keep the maintenance, got status=%s attempts=%d reason=%q maintenance=%q", status, attempts, reason, maintenance)
	}
	for attempt := 2; attempt <= tenantRestoreMaxAttempts; attempt++ {
		if _, err := g.DB().Exec(ctx, "UPDATE public.tenant_restore SET next_attempt_at=NOW() WHERE id=$1", restore.Id); err != nil {
			t.Fatal(err)
		}
		_ = TenantBackup().ProcessRestores(context.Background())
	}
	status, attempts, _, maintenance = restoreTaskState(t, restore.Id, tenantID)
	if status != tenantRestoreFailed || attempts != tenantRestoreMaxAttempts || maintenance != "manual" {
		t.Fatalf("the third failure must fail the restore and keep the maintenance, got status=%s attempts=%d maintenance=%q", status, attempts, maintenance)
	}

	// 备份文件不在了：直接失败，不重试。
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	restore, err = TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	err = TenantBackup().ProcessRestores(context.Background())
	if e := bizfixture.ExpectClientError(err, "backup.file_not_found"); e != nil {
		t.Fatal(e)
	}
	status, attempts, reason, maintenance = restoreTaskState(t, restore.Id, tenantID)
	if status != tenantRestoreFailed || attempts != 1 || reason != "backup.file_not_found" || maintenance != "manual" {
		t.Fatalf("a missing backup file must fail at once and keep the maintenance, got status=%s attempts=%d reason=%q maintenance=%q", status, attempts, reason, maintenance)
	}
	list, err := TenantBackup().ListRestores(memberRestoreContext(), &model.TenantRestoreListInput{BackupId: backup.Id, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 2 || list.Items[0].Id != restore.Id || list.Items[0].Error != "备份文件不存在" || list.Items[0].Renamed == nil {
		t.Fatalf("the restore list must show the newest task with its translated reason, got %+v", list)
	}
}

// 执行恢复的 Server 第 3 次也中途退出（任务留在 running、租约过期）时，下一次领取把它标为失败，不再领；维护保持。
func TestInterruptedTenantRestoreFailsAfterTheLastAttemptPostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	backup, err := exportBackupNow(ctx, tenantID, "中断测试")
	if err != nil {
		t.Fatal(err)
	}
	restore, err := TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant_restore SET status='running', attempts=$2, lease_token='lost',
		lease_until=NOW() - INTERVAL '1 second' WHERE id=$1`, restore.Id, tenantRestoreMaxAttempts); err != nil {
		t.Fatal(err)
	}
	if err := TenantBackup().ProcessRestores(context.Background()); err != nil {
		t.Fatal(err)
	}
	status, attempts, reason, maintenance := restoreTaskState(t, restore.Id, tenantID)
	if status != tenantRestoreFailed || attempts != tenantRestoreMaxAttempts || reason != "backup.restore_interrupted_limit" || maintenance != "manual" {
		t.Fatalf("got status=%s attempts=%d reason=%q maintenance=%q", status, attempts, reason, maintenance)
	}
}

// 恢复会员资料不进出维护：租户在发起时已经手动设了维护，执行中和做完后都保持。
func TestMemberProfileRestoreKeepsTheManualMaintenancePostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	memberID := snowflake.GenID()
	insertRestoreMember(t, tenantID, memberID, "maint_"+tenantID, "", "备份时的昵称", nil, nil)
	backup, err := exportBackupNow(ctx, tenantID, "维护测试")
	if err != nil {
		t.Fatal(err)
	}
	execMemberSQL(t, tenantID, `UPDATE tenant_member SET nickname='错的昵称' WHERE tenant_id=$1 AND id=$2`, tenantID, memberID)
	if _, err := TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeChanged}); err != nil {
		t.Fatal(err)
	}
	var during bool
	memberRestoreBatchHook = func(int) error {
		var err error
		during, err = tenancy.InMaintenance(context.Background(), tenantID)
		return err
	}
	t.Cleanup(func() { memberRestoreBatchHook = nil })
	runMemberRestores(t, ctx)
	after, err := tenancy.InMaintenance(ctx, tenantID)
	if err != nil || !during || !after {
		t.Fatalf("the tenant must stay in maintenance during and after the member profile restore, got during=%v after=%v err=%v", during, after, err)
	}
	if nickname := memberRow(t, tenantID, memberID)["nickname"].String(); nickname != "备份时的昵称" {
		t.Fatalf("the member profile must be restored, got %q", nickname)
	}
}
