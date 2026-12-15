package backup

import (
	"context"
	"os"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// restoreTaskState 读出恢复任务的状态、次数和原因，以及租户现在的维护状态指向的任务（不在维护中时为空）。
func restoreTaskState(t *testing.T, restoreID, tenantID string) (status string, attempts int, reason, maintenanceTask string) {
	t.Helper()
	ctx := context.Background()
	row, err := g.DB().GetOne(ctx, "SELECT status, attempts, error FROM public.tenant_restore WHERE id=$1", restoreID)
	if err != nil {
		t.Fatal(err)
	}
	task, err := g.DB().GetValue(ctx, "SELECT task_id FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return row["status"].String(), row["attempts"].Int(), row["error"].String(), task.String()
}

func backupPath(t *testing.T, backupID string) string {
	t.Helper()
	path, err := g.DB().GetValue(context.Background(), "SELECT path FROM public.tenant_backup_record WHERE id=$1", backupID)
	if err != nil {
		t.Fatal(err)
	}
	return path.String()
}

// 同一租户同时只能有一个恢复：恢复回原租户发起时就让租户进入维护（原因、任务、发起人），排队或进行中时再发起恢复回原租户、
// 恢复会员资料都报 backup.restore_in_progress；会员资料恢复排队时发起恢复回原租户也一样。别的租户不受影响。
func TestTenantRestoresAreMutuallyExclusivePostgres(t *testing.T) {
	tenantID, otherTenant := newMemberRestoreTenant(t), newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	backup, err := TenantBackup().ExportArchive(ctx, tenantID, "互斥测试")
	if err != nil {
		t.Fatal(err)
	}
	otherBackup, err := TenantBackup().ExportArchive(ctx, otherTenant, "互斥测试")
	if err != nil {
		t.Fatal(err)
	}

	restore, err := TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	if restore.Status != tenantRestoreQueued || restore.TenantId != tenantID || restore.Id == "" {
		t.Fatalf("the restore must only be queued, got %+v", restore)
	}
	state, err := tenancy.Maintenance(ctx, tenantID)
	if err != nil || state == nil || state.Reason != maintenanceReasonRestore || state.TaskId != restore.Id ||
		state.StartedBy != 1 || state.StartedByName != "admin" || state.StartedAt == nil {
		t.Fatalf("queuing a restore must put the tenant into maintenance with its reason, task and operator, got %+v err=%v", state, err)
	}
	_, err = TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if e := bizfixture.ExpectClientError(err, restoreInProgressKey); e != nil {
		t.Fatalf("a second restore: %v", e)
	}
	_, err = TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeChanged})
	if e := bizfixture.ExpectClientError(err, restoreInProgressKey); e != nil {
		t.Fatalf("a member profile restore during a restore: %v", e)
	}
	if _, err := TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: otherBackup.Id, Scope: memberRestoreScopeChanged}); err != nil {
		t.Fatalf("another tenant must not be affected: %v", err)
	}

	// 恢复结束后（这里直接标成失败）可以发起会员资料恢复；它排队时又不能发起恢复回原租户。
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant_restore SET status='failed' WHERE id=$1", restore.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeChanged}); err != nil {
		t.Fatal(err)
	}
	_, err = TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if e := bizfixture.ExpectClientError(err, restoreInProgressKey); e != nil {
		t.Fatalf("a restore while a member profile restore is queued: %v", e)
	}
}

// 恢复失败时解除维护：备份文件在排队之后不在了（再试也不会成功）时直接失败；读备份出错这类报错按 10 秒、30 秒重试，
// 等待重试期间维护保持，第 3 次仍失败时失败并解除维护。原因存编码，列表按查看人的语言显示。
func TestFailedTenantRestoreReleasesMaintenancePostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	backup, err := TenantBackup().ExportArchive(ctx, tenantID, "失败测试")
	if err != nil {
		t.Fatal(err)
	}
	path := backupPath(t, backup.Id)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// 备份文件内容坏了：不是给人看的报错，重试。
	restore, err := TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.WriteFile(path, raw, 0o600) })
	if err := TenantBackup().ProcessRestores(context.Background()); err == nil {
		t.Fatal("a broken backup file must fail the attempt")
	}
	status, attempts, reason, maintenance := restoreTaskState(t, restore.Id, tenantID)
	if status != tenantRestoreQueued || attempts != 1 || reason == "" || maintenance != restore.Id {
		t.Fatalf("a retryable failure must queue a retry and keep the maintenance, got status=%s attempts=%d reason=%q maintenance=%q", status, attempts, reason, maintenance)
	}
	for attempt := 2; attempt <= tenantRestoreMaxAttempts; attempt++ {
		if _, err := g.DB().Exec(ctx, "UPDATE public.tenant_restore SET next_attempt_at=NOW() WHERE id=$1", restore.Id); err != nil {
			t.Fatal(err)
		}
		_ = TenantBackup().ProcessRestores(context.Background())
	}
	status, attempts, _, maintenance = restoreTaskState(t, restore.Id, tenantID)
	if status != tenantRestoreFailed || attempts != tenantRestoreMaxAttempts || maintenance != "" {
		t.Fatalf("the third failure must fail the restore and release the maintenance, got status=%s attempts=%d maintenance=%q", status, attempts, maintenance)
	}

	// 备份文件不在了：直接失败，不重试。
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
	if status != tenantRestoreFailed || attempts != 1 || reason != "backup.file_not_found" || maintenance != "" {
		t.Fatalf("a missing backup file must fail at once and release the maintenance, got status=%s attempts=%d reason=%q maintenance=%q", status, attempts, reason, maintenance)
	}
	list, err := TenantBackup().ListRestores(memberRestoreContext(), &model.TenantRestoreListInput{BackupId: backup.Id, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 2 || list.Items[0].Id != restore.Id || list.Items[0].Error != "备份文件不存在" || list.Items[0].Renamed == nil {
		t.Fatalf("the restore list must show the newest task with its translated reason, got %+v", list)
	}
}

// 执行恢复的 Server 第 3 次也中途退出（任务留在 running、租约过期）时，下一次领取把它标为失败并解除维护，不再领。
func TestInterruptedTenantRestoreFailsAfterTheLastAttemptPostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	backup, err := TenantBackup().ExportArchive(ctx, tenantID, "中断测试")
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
	if status != tenantRestoreFailed || attempts != tenantRestoreMaxAttempts || reason != "backup.restore_interrupted_limit" || maintenance != "" {
		t.Fatalf("got status=%s attempts=%d reason=%q maintenance=%q", status, attempts, reason, maintenance)
	}
}

// 启动时清掉卡住的维护：指向不存在的任务、已经结束的任务的维护解除，指向排队中任务的保留。
func TestStaleMaintenanceIsReleasedAtStartPostgres(t *testing.T) {
	missing, finished, queued := newMemberRestoreTenant(t), newMemberRestoreTenant(t), newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	backup, err := TenantBackup().ExportArchive(ctx, queued, "维护清理测试")
	if err != nil {
		t.Fatal(err)
	}
	restore, err := TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	finishedTask := snowflake.GenID()
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_member_restore (id, tenant_id, backup_id, scope, status, finished_at)
		VALUES ($1, $2, '1', 'changed', 'success', NOW())`, finishedTask, finished); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, reason, task_id) VALUES ($1, 'restore', $2), ($3, 'member_restore', $4)`,
		missing, snowflake.GenID(), finished, finishedTask); err != nil {
		t.Fatal(err)
	}
	if _, err := releaseStaleMaintenance(context.Background()); err != nil {
		t.Fatal(err)
	}
	for tenantID, want := range map[string]string{missing: "", finished: "", queued: restore.Id} {
		state, err := tenancy.Maintenance(ctx, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if state != nil {
			got = state.TaskId
		}
		if got != want {
			t.Errorf("tenant %s maintenance task = %q, want %q", tenantID, got, want)
		}
	}
}

// 恢复会员资料开始执行前让租户进入维护（原因 member_restore），执行中一直保持，做完后解除。
func TestMemberProfileRestoreHoldsMaintenanceWhileRunningPostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	memberID := snowflake.GenID()
	insertRestoreMember(t, tenantID, memberID, "maint_"+tenantID, "", "备份时的昵称", nil, nil)
	backup, err := TenantBackup().ExportArchive(ctx, tenantID, "维护测试")
	if err != nil {
		t.Fatal(err)
	}
	execMemberSQL(t, tenantID, `UPDATE tenant_member SET nickname='错的昵称' WHERE tenant_id=$1 AND id=$2`, tenantID, memberID)
	created, err := TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeChanged})
	if err != nil {
		t.Fatal(err)
	}
	if state, err := tenancy.Maintenance(ctx, tenantID); err != nil || state != nil {
		t.Fatalf("a queued member profile restore must not put the tenant into maintenance yet, got %+v err=%v", state, err)
	}
	var during *tenancy.MaintenanceState
	memberRestoreBatchHook = func(int) error {
		var err error
		during, err = tenancy.Maintenance(context.Background(), tenantID)
		return err
	}
	t.Cleanup(func() { memberRestoreBatchHook = nil })
	runMemberRestores(t, ctx)
	if during == nil || during.Reason != maintenanceReasonMemberRestore || during.TaskId != created.Id {
		t.Fatalf("the tenant must be in maintenance while the member profile restore runs, got %+v", during)
	}
	status, err := g.DB().GetValue(ctx, "SELECT status FROM public.tenant_member_restore WHERE id=$1", created.Id)
	if err != nil || status.String() != "success" {
		t.Fatalf("status = %v err=%v", status, err)
	}
	if state, err := tenancy.Maintenance(ctx, tenantID); err != nil || state != nil {
		t.Fatalf("the maintenance must end with the member profile restore, got %+v err=%v", state, err)
	}
}
