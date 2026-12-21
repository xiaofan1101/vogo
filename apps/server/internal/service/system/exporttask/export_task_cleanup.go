package exporttask

import (
	"context"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/service/configcenter"
	"vogo/internal/service/dashboard"
	systemattachment "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
	systemmaintenance "vogo/internal/service/system/maintenance"
)

// CleanupExpired 清理各租户过期的导出文件和没有导出任务引用的孤儿导出文件；某个文件或租户失败时跳过它继续处理其他的，最后汇总报错。
func (s *Service) CleanupExpired(ctx context.Context) error {
	scopes, err := tenancy.ListWritableTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	var errs []error
	for _, scope := range scopes {
		errs = append(errs, s.cleanupExpiredForTenant(ctx, scope.Id))
	}
	return errors.Join(errs...)
}

func (s *Service) cleanupExpiredForTenant(ctx context.Context, tenantID string) error {
	return errors.Join(s.cleanupExpiredArtifactsForTenant(ctx, tenantID), cleanupOrphanGeneratedFilesForTenant(ctx, tenantID))
}

func (s *Service) cleanupExpiredArtifactsForTenant(ctx context.Context, tenantID string) error {
	var errs []error
	for range systemmaintenance.DatabaseMaintenanceMaxBatches {
		var artifacts []systemmaintenance.ExpiredExportTaskArtifact
		if err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			var err error
			artifacts, err = systemmaintenance.ClaimExpiredExportArtifactsTx(ctx, tx, tenantID, systemmaintenance.DatabaseMaintenanceBatchSize)
			return err
		}); err != nil {
			return errors.Join(append(errs, err)...)
		}
		if len(artifacts) == 0 {
			return errors.Join(errs...)
		}
		for _, artifact := range artifacts {
			if err := clearExpiredExportArtifact(ctx, tenantID, artifact); err != nil {
				errs = append(errs, inputerror.Wrap(err, "export.cleanup_expired_failed", i18n.Params{"tenant": tenantID, "task": artifact.Id}))
			}
		}
		if len(artifacts) < systemmaintenance.DatabaseMaintenanceBatchSize {
			return errors.Join(errs...)
		}
	}
	return errors.Join(errs...)
}

// cleanupOrphanGeneratedFilesForTenant 把登记超过 OrphanGeneratedAttachmentMinAge、没有任何导出任务引用的导出文件交给永久删除队列。
// 导出任务回写 attachment_id 之前进程退出、回写失败后删除也失败、租约过期重跑覆盖了 attachment_id 都会留下这种文件。
// 每个文件单独一个事务：某个文件清理失败时跳过它继续处理其他的，最后汇总报错。
func cleanupOrphanGeneratedFilesForTenant(ctx context.Context, tenantID string) error {
	createdBefore := time.Now().Add(-systemmaintenance.OrphanGeneratedAttachmentMinAge)
	var ids []int64
	if err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		ids, err = systemmaintenance.ListOrphanGeneratedAttachmentsTx(ctx, tx, tenantID, createdBefore, systemmaintenance.DatabaseMaintenanceBatchSize)
		return err
	}); err != nil {
		return inputerror.Wrap(err, "export.cleanup_orphan_list_failed", i18n.Params{"tenant": tenantID})
	}
	var errs []error
	for _, id := range ids {
		if err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			return systemmaintenance.PurgeOrphanGeneratedAttachmentTx(ctx, tx, tenantID, createdBefore, id)
		}); err != nil {
			errs = append(errs, inputerror.Wrap(err, "export.cleanup_orphan_failed", i18n.Params{"tenant": tenantID, "attachment": id}))
		}
	}
	return errors.Join(errs...)
}

// clearExpiredExportArtifact 在同一个事务里删除过期导出的文件（申请永久删除）并清掉导出任务的 attachment_id。分成两个事务时，
// 文件删了而清编号失败或进程退出，导出任务就以强关系指向已删除的文件，直到下一轮重试。
func clearExpiredExportArtifact(ctx context.Context, tenantID string, artifact systemmaintenance.ExpiredExportTaskArtifact) error {
	return tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if artifact.AttachmentId > 0 {
			if err := systemattachment.DeleteAttachmentsTx(ctx, tx, tenantID, systemattachment.SystemAttachmentDeleterID, []int64{artifact.AttachmentId}); err != nil {
				return err
			}
		}
		return systemmaintenance.ClearExpiredExportAttachmentTx(ctx, tx, tenantID, artifact)
	})
}

// CleanupOperationsRetentionCron 先清理过期导出文件，再按保留天数清理各租户的运维数据，并按保留数清理配置中心发布记录和发布通知。
// 任一步骤或租户失败都不影响其余步骤和租户，最后汇总报错。
func CleanupOperationsRetentionCron(ctx context.Context) error {
	errs := []error{exportTaskSvc.CleanupExpired(ctx)}
	scopes, err := tenancy.ListWritableTenantScopes(ctx, false)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, scope := range scopes {
		if err := tenancy.WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			days := func(key string, fallback int) int {
				return systemconfig.RetentionDays(key, configSvc.RuntimeIntForTenantTx(ctx, tx, scope.Id, key, fallback), fallback)
			}
			var (
				telemetryRetentionDays = days("monitor.telemetryRetentionDays", 30)
				queueRetentionDays     = days("audit.queue.retentionDays", 30)
				instanceRetentionDays  = days("audit.configInstance.retentionDays", 7)
				cronLogRetentionDays   = days("audit.cronLog.retentionDays", 180)
			)
			now := time.Now()
			telemetryCutoff := now.Add(-time.Duration(telemetryRetentionDays) * 24 * time.Hour)
			queueCutoff := now.Add(-time.Duration(queueRetentionDays) * 24 * time.Hour)
			instanceCutoff := now.Add(-time.Duration(instanceRetentionDays) * 24 * time.Hour)
			cronLogCutoff := now.Add(-time.Duration(cronLogRetentionDays) * 24 * time.Hour)
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "monitor_request_bucket", "bucket_at", scope.Id, telemetryCutoff); err != nil {
				return err
			}
			// 请求统计的按天汇总和一分钟聚合桶同一保留期；工作台的登录计数只画最近 30 天。
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "monitor_request_daily", "stat_date", scope.Id, telemetryCutoff); err != nil {
				return err
			}
			loginDailyCutoff := now.Add(-time.Duration(dashboard.LoginDailyRetentionDays) * 24 * time.Hour)
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_login_daily", "stat_date", scope.Id, loginDailyCutoff); err != nil {
				return err
			}
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_attachment_delete_queue", "processed_at", scope.Id, queueCutoff); err != nil {
				return err
			}
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "monitor_alert_delivery", "updated_at", scope.Id, queueCutoff); err != nil {
				return err
			}
			// 系统任务每天写入上万条日志，每天清一次跟不上写入速度，随每小时的运维清理一起删除。
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_cron_log", "created_at", scope.Id, cronLogCutoff); err != nil {
				return err
			}
			// 已结束且文件已清理的导出任务记录与终态队列同一保留期。
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_export_task", "updated_at", scope.Id, queueCutoff); err != nil {
				return err
			}
			return systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "config_instance", "last_seen_at", scope.Id, instanceCutoff)
		}); err != nil {
			errs = append(errs, inputerror.Wrap(err, "export.cleanup_operations_failed", i18n.Params{"tenant": scope.Id}))
		}
	}
	// 发布记录每条带完整快照，按批独立提交，不放进上面每个租户的单个事务。
	errs = append(errs, configcenter.CleanupReleaseHistoryCron(ctx))
	globalRetentionDays := configSvc.RuntimeIntForTenant(ctx, "default", "monitor.telemetryRetentionDays", 30)
	if globalRetentionDays < 1 {
		globalRetentionDays = 30
	}
	globalCutoff := time.Now().Add(-time.Duration(globalRetentionDays) * 24 * time.Hour)
	errs = append(errs, g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		return systemmaintenance.DeleteGlobalRetentionBatchesTx(ctx, tx, "monitor_host_sample", "sampled_at", globalCutoff)
	}))
	return errors.Join(errs...)
}

var exportTaskSvc = New()

var configSvc = systemconfig.New()
