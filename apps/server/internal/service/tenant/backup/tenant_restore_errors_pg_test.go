package backup

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// platformRequestContext 是平台超级管理员（初始化数据里的 admin，ID 1）经过操作日志中间件的请求上下文。
func platformRequestContext() context.Context {
	ctx, _ := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1}), 0)
	return ctx
}

func cleanupTenantBackupRecords(t *testing.T, tenantID string) {
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup backup records: %v", err)
		}
	})
}

// 备份记录还在、文件已经不在时，恢复返回「备份文件不存在」（和下载一样）。修复前读文件的报错原样返回，接口返回「系统内部错误」(500)。
func TestRestoringABackupWhoseFileIsGoneIsAClientErrorPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := platformRequestContext()
	cleanupTenantBackupRecords(t, tenantID)
	backupID := fmt.Sprint(snowflake.GenID())
	missing := filepath.Join(t.TempDir(), tenantID+"-missing.json")
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_backup_record (id,tenant_id,type,status,path,driver) VALUES ($1,$2,'manual','success',$3,'local')`,
		backupID, tenantID, missing); err != nil {
		t.Fatal(err)
	}

	_, err := TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backupID})
	if e := bizfixture.ExpectClientError(err, "backup.file_not_found"); e != nil {
		t.Fatal(e)
	}
}

// 同步归档（删除租户前）失败时原样返回给人看的编码。修复前本次尝试和收尾的报错用 errors.Join 合并，gerror 取不到里面的编码，
// 读不到租户这类给人看的报错也变成「系统内部错误」(500)。
func TestArchiveFailuresKeepTheirClientErrorCodePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := platformRequestContext()
	cleanupTenantBackupRecords(t, tenantID)
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET deleted_at=NOW() WHERE id=$1", tenantID); err != nil {
		t.Fatal(err)
	}

	_, err := TenantBackup().ExportArchive(ctx, tenantID, "backup.archive_remark_before_delete")
	if e := bizfixture.ExpectClientError(err, "tenant.not_found"); e != nil {
		t.Fatal(e)
	}
}

// 恢复事务锁住租户行后再核对一次租户还能恢复：读备份文件期间清除任务开始或做完了清除时拒绝，返回和读文件前一样的编码。
// 数据已清除的租户不能恢复数据（2026-12-15 维护人定，只能下载备份）；清除做到一半一部分数据已经删了，同样拒绝。
func TestRestoreRechecksTheTenantStateInsideTheRestoreTransactionPostgres(t *testing.T) {
	for _, tc := range []struct {
		name          string
		archiveStatus string
		want          string
	}{
		{name: "purged while the backup was read", archiveStatus: tenantArchivePurged, want: "backup.tenant_purged_cannot_restore"},
		{name: "purging while the backup was read", archiveStatus: tenantArchivePurging, want: "backup.tenant_purging"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
				tenantID := fmt.Sprintf("restore_state_%d", snowflake.GenID()%1_000_000_000)
				if _, err := tx.ExecContext(ctx, `INSERT INTO public.tenant (id,name,status,deleted_at,archive_status,archived_at,purge_after)
					VALUES ($1,$1,1,NOW(),$2,NOW(),NOW()-INTERVAL '1 minute')`, tenantID, tc.archiveStatus); err != nil {
					return err
				}
				return bizfixture.ExpectClientError(restoreTenantMetadataTx(ctx, tx, tenantID), tc.want)
			})
		})
	}
}
