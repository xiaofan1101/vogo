package backup

import (
	"context"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
)

// ensureBackupAfterTenantOpened 拒绝把租户这次开通之前的备份恢复回原租户：数据已清除的租户用原租户号重新开通后是一个全新的
// 租户（租户行是重新开通时新插入的），以前的备份（含删除前的归档）属于旧租户，只能下载，不能恢复到新租户上。
// 按备份记录的创建时间和租户行的创建时间（这次开通的时间）比较；没重新开通过的租户，备份都晚于它的开通时间，不受影响。
func ensureBackupAfterTenantOpened(ctx context.Context, backupId, tenantId string) error {
	older, err := pgmodel.Public(ctx, dao.TenantBackupRecord).As("b").Unscoped().
		InnerJoin("public."+dao.Tenant.Table()+" t", "t.id = b.tenant_id").
		Where("b.id = ? AND t.id = ? AND b.created_at < t.created_at", backupId, tenantId).
		Count()
	if err != nil {
		return err
	}
	if older > 0 {
		return inputerror.Invalid("tenant.backup_before_reprovision")
	}
	return nil
}
