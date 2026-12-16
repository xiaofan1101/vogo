package tenant

import (
	"context"

	"vogo/internal/model"
	tenantbackup "vogo/internal/service/tenant/backup"
)

// exportTenantBackupNow 把租户设为维护（备份要在维护期间做），排一份人工备份并马上处理完（测试不起后台任务），返回这份备份。
// 租户留在维护中，接着可以恢复。
func exportTenantBackupNow(ctx context.Context, tenantID, remark string) (*model.TenantBackupExportOutput, error) {
	if err := tenantbackup.TenantBackup().SetManualMaintenance(ctx, tenantID, true); err != nil {
		return nil, err
	}
	backup, err := tenantbackup.TenantBackup().Export(ctx, &model.TenantBackupExportInput{TenantId: tenantID, Remark: remark})
	if err != nil {
		return nil, err
	}
	return backup, tenantbackup.TenantBackup().ProcessExports(context.WithoutCancel(ctx))
}
