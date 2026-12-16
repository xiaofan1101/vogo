package backup

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/resourceguard"
	"vogo/internal/model"
	"vogo/utility/snowflake"
)

// backupRecordState 读出备份记录的状态、次数、报错编码和断点。
func backupRecordState(t *testing.T, id string) (status string, attempts int, reason string, checkpoint backupCheckpoint) {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), "SELECT status, attempts, error, COALESCE(progress::text, '') AS progress FROM public.tenant_backup_record WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	if raw := row["progress"].String(); raw != "" {
		if err := json.Unmarshal([]byte(raw), &checkpoint); err != nil {
			t.Fatal(err)
		}
	}
	return row["status"].String(), row["attempts"].Int(), row["error"].String(), checkpoint
}

// retryBackupNow 让等待重试的备份马上可以领取。
func retryBackupNow(t *testing.T, id string) {
	t.Helper()
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant_backup_record SET next_attempt_at=NOW()-INTERVAL '1 second' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
}

// manifestTables 返回备份文件里每张表的行数和校验值。
func manifestTables(t *testing.T, path, tenantID string) []backupManifestTable {
	t.Helper()
	archive, err := openBackupArchive(path, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	return archive.manifest.Tables
}

// 2026-12-16 维护人定：备份按批断点续做，每 5000 行记一次断点。一次尝试在一张表做到一半时中断，下一次尝试从断点接着做，不再读
// 断点以前的行；拼出的备份每张表的行数和库里一致、校验值对得上，和不中断做出的备份逐表相同；做完后片段目录删掉。
func TestInterruptedBackupResumesFromItsCheckpointPostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	rows := 2*backupBatchRows + 1
	execMemberSQL(t, tenantID, `INSERT INTO admin_notice (id, tenant_id, title)
		SELECT $2::bigint + g, $1, 'notice ' || g FROM generate_series(1, $3::int) g`, tenantID, snowflake.GenID(), rows)
	if err := TenantBackup().SetManualMaintenance(ctx, tenantID, true); err != nil {
		t.Fatal(err)
	}
	var checkpoints []int64 // admin_notice 每次记断点时的行数
	backupCheckpointHook = func(table string, state backupTableCheckpoint) error {
		if table != "admin_notice" {
			return nil
		}
		checkpoints = append(checkpoints, state.Rows)
		if len(checkpoints) == 1 {
			return errors.New("the server stopped")
		}
		return nil
	}
	t.Cleanup(func() { backupCheckpointHook = nil })
	backup, err := TenantBackup().Export(ctx, &model.TenantBackupExportInput{TenantId: tenantID, Remark: "断点续做"})
	if err != nil {
		t.Fatal(err)
	}
	_ = TenantBackup().ProcessExports(context.Background())
	status, attempts, _, checkpoint := backupRecordState(t, backup.Id)
	notice := slices.IndexFunc(checkpoint.Tables, func(table backupTableCheckpoint) bool { return table.Name == "admin_notice" })
	if status != "queued" || attempts != 1 || notice < 0 || checkpoint.Tables[notice].Rows != backupBatchRows || checkpoint.Tables[notice].Done {
		t.Fatalf("the interrupted attempt must leave a checkpoint after the first batch, got status=%s attempts=%d checkpoint=%+v", status, attempts, checkpoint)
	}
	for _, table := range checkpoint.Tables[:notice] {
		if !table.Done {
			t.Fatalf("the tables before admin_notice must be done, got %+v", table)
		}
	}

	retryBackupNow(t, backup.Id)
	if err := TenantBackup().ProcessExports(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []int64{backupBatchRows, 2 * backupBatchRows, int64(rows)}; !slices.Equal(checkpoints, want) {
		t.Fatalf("the second attempt must go on from the checkpoint, admin_notice checkpoints = %v, want %v", checkpoints, want)
	}
	status, attempts, _, _ = backupRecordState(t, backup.Id)
	if status != "success" || attempts != 2 {
		t.Fatalf("the resumed backup must succeed on the second attempt, got status=%s attempts=%d", status, attempts)
	}
	path := backupPath(t, backup.Id)
	assertManifestMatchesDatabase(t, path, tenantID)
	if _, err := os.Stat(backupPartsDir(tenantBackupExportJob{id: backup.Id, path: path})); !os.IsNotExist(err) {
		t.Fatalf("the parts must be removed after the backup succeeds, got %v", err)
	}

	backupCheckpointHook = nil
	whole, err := exportBackupNow(ctx, tenantID, "不中断")
	if err != nil {
		t.Fatal(err)
	}
	resumed, uninterrupted := manifestTables(t, path, tenantID), manifestTables(t, backupPath(t, whole.Id), tenantID)
	if !slices.Equal(resumed, uninterrupted) {
		t.Fatalf("the resumed backup must hold exactly what an uninterrupted backup holds:\nresumed       %+v\nuninterrupted %+v", resumed, uninterrupted)
	}
}

// 磁盘剩余空间不够（低于 10% 或 5 GB）时备份停下，记 backup.disk_space_low 等下一次重试；数据导出也一样。
func TestBackupStopsWhenTheDiskIsAlmostFullPostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	if err := TenantBackup().SetManualMaintenance(ctx, tenantID, true); err != nil {
		t.Fatal(err)
	}
	previous := resourceguard.DiskMinFreeBytes
	resourceguard.DiskMinFreeBytes = math.MaxUint64
	t.Cleanup(func() { resourceguard.DiskMinFreeBytes = previous })
	backup, err := TenantBackup().Export(ctx, &model.TenantBackupExportInput{TenantId: tenantID, Remark: "磁盘不足"})
	if err != nil {
		t.Fatal(err)
	}
	_ = TenantBackup().ProcessExports(context.Background())
	if status, attempts, reason, _ := backupRecordState(t, backup.Id); status != "queued" || attempts != 1 || reason != "backup.disk_space_low" {
		t.Fatalf("a backup must stop when the disk is almost full, got status=%s attempts=%d reason=%q", status, attempts, reason)
	}

	resourceguard.DiskMinFreeBytes = previous
	retryBackupNow(t, backup.Id)
	if err := TenantBackup().ProcessExports(context.Background()); err != nil {
		t.Fatal(err)
	}
	if status, _, _, _ := backupRecordState(t, backup.Id); status != "success" {
		t.Fatalf("the backup must go on once there is room again, got %s", status)
	}
}
