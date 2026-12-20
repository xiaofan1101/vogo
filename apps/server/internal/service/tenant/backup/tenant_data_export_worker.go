package backup

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

const (
	// tenantDataExportWorkers 是每个服务实例领取数据导出的 worker 数。
	tenantDataExportWorkers = 2
	// tenantDataExportMaxRunning 是全平台同时执行的数据导出上限：导出读全部表和全部附件，限制并发保护数据库和存储。
	tenantDataExportMaxRunning = 2
	// tenantDataExportClaimLock 串行化各实例的领取，让「统计执行中的数量再领取」不会被并发领取超出上限。
	tenantDataExportClaimLock = "tenant-data-export-claim"
)

// claimDataExportJob 领取一个排队或租约已过期的数据导出。全平台执行中（租约有效）的导出已达上限时不领取，
// 其余导出继续排队。
func (s *TenantBackupService) claimDataExportJob(ctx context.Context) (job tenantBackupExportJob, err error) {
	if err = ensureBackupOutsideTransaction(ctx); err != nil {
		return job, err
	}
	var rejected error
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantDataExportClaimLock); err != nil {
			return err
		}
		if err := failExpiredBackupAttemptsTx(ctx, tx); err != nil {
			return err
		}
		running, err := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).
			Where(do.TenantBackupRecord{Type: tenantDataExportType, Status: "running"}).Where("lease_until > NOW()").Count()
		if err != nil || running >= tenantDataExportMaxRunning {
			return err
		}
		var row entity.TenantBackupRecord
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).
			Fields("id,tenant_id,type,status,path,driver,attempts,storage_config_id,language").
			Where("type", tenantDataExportType).WhereLT("attempts", tenantBackupMaxAttempts).
			Where("(status = 'queued' AND next_attempt_at <= NOW()) OR (status = 'running' AND lease_until <= NOW())").
			// 2026-12-16 维护人定：维护期间不导出。排队的导出等维护结束再做（建导出是租户的写请求，维护期间本来就建不了）。
			Where(tenancy.NotInMaintenanceCondition("tenant_backup_record.tenant_id")).
			Order("next_attempt_at,created_at,id").Limit(1).LockUpdateSkipLocked().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == "" {
			return nil
		}
		job, rejected, err = startTenantBackupAttemptTx(ctx, tx, row)
		return err
	})
	if err == nil {
		err = rejected
	}
	return job, err
}
