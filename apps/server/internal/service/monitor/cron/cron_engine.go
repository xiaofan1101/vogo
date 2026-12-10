package cron

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	monitorservice "vogo/internal/service/monitor"
	systemattachment "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/service/system/exporttask"
	systemmaintenance "vogo/internal/service/system/maintenance"
	systemstorage "vogo/internal/service/system/storage"
	tenantservice "vogo/internal/service/tenant"
	tenantbackup "vogo/internal/service/tenant/backup"
)

// CronFunc owns its short transactions. The scheduler never holds a database
// transaction while executing a handler or waiting for external services.
type CronFunc func(context.Context) error

type sCronEngine struct {
	mu        sync.RWMutex
	registry  map[string]CronFunc
	startOnce sync.Once
	slots     chan struct{}
}

var cronEngineService = &sCronEngine{registry: make(map[string]CronFunc)}

// cleanupCronTargets 是按保留期、过期或定时删除数据的内置定时任务，登记进清理目录（cleanupcatalog）。
var cleanupCronTargets = []string{"attachment_delete_queue", "cleanExpiredLogs", "ops_retention_cleanup", "tenant_archive_purge"}

func init() {
	handlers := builtInCronFuncs()
	for _, target := range cleanupCronTargets {
		cleanupcatalog.Register("cron:"+target, handlers[target])
	}
}

func CronEngine() *sCronEngine { return cronEngineService }

func (s *sCronEngine) Register(name string, fn CronFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.registry[name] = fn
}

func (s *sCronEngine) handler(name string) (CronFunc, bool) {
	s.mu.RLock()
	fn, ok := s.registry[name]
	s.mu.RUnlock()
	if !ok {
		fn, ok = builtInCronFuncs()[name]
	}
	return fn, ok
}

// Start starts a bounded worker pool. Definitions and pending executions remain
// authoritative in PostgreSQL; no instance keeps a private schedule registry.
func (s *sCronEngine) Start(ctx context.Context) error {
	s.startOnce.Do(func() {
		s.slots = make(chan struct{}, cronWorkerLimit)
		go s.schedulerLoop(ctx)
	})
	return nil
}

func builtInCronFuncs() map[string]CronFunc {
	return map[string]CronFunc{
		"cleanExpiredLogs":          cleanExpiredLogs,
		"tenant_expire_check":       tenantservice.TenantCron().CheckExpire,
		"tenant_expire_notify":      tenantservice.TenantCron().NotifyExpiring,
		"attachment_delete_queue":   systemattachment.Attachment().ProcessDeleteQueue,
		"monitor_collect":           monitorservice.CollectHostSamplesCron,
		"monitor_alert_evaluate":    monitorservice.EvaluateMonitorAlertsCron,
		"export_task_process":       exporttask.ProcessExportTasksCron,
		"ops_retention_cleanup":     cleanupOperationsRetention,
		"sms_send_recovery":         systemmaintenance.RecoverStaleSmsSendsCron,
		"tenant_archive_purge":      systemmaintenance.PurgeArchivedTenantsCron,
		"orphan_integrity_scan":     systemmaintenance.ScanOrphanDataCron,
		"storage_migration_process": systemstorage.ProcessStorageMigrationsCron,
	}
}

// cleanupOperationsRetention 是每小时的运维历史数据清理，顺带删除过了保留期的租户数据导出文件和超过 24 小时没有继续的
// 大文件分片上传；几部分互不影响，最后汇总报错。
func cleanupOperationsRetention(ctx context.Context) error {
	return errors.Join(
		exporttask.CleanupOperationsRetentionCron(ctx),
		tenantbackup.TenantDataExport().CleanupExpired(ctx),
		systemattachment.CleanupExpiredChunkUploadsCron(ctx),
	)
}

// ValidateTask 表达式和调用目标都是使用者能改正的输入，返回明确提示而不是内部错误。
func (s *sCronEngine) ValidateTask(_ context.Context, invokeTarget, expression string) error {
	if _, ok := s.handler(strings.TrimSpace(invokeTarget)); !ok {
		return inputerror.Invalid("cron.handler_not_registered", i18n.Params{"target": invokeTarget})
	}
	// planCronSchedule 的报错已是按编码创建的输入错误，原样返回。
	if _, _, err := planCronSchedule(expression, 0, time.Time{}, time.Now()); err != nil {
		return err
	}
	return nil
}

func isGlobalCronFunc(invokeTarget string) bool {
	switch invokeTarget {
	case "cleanExpiredLogs", "tenant_expire_check", "tenant_expire_notify", "attachment_delete_queue", "monitor_collect", "monitor_alert_evaluate", "export_task_process", "ops_retention_cleanup", "sms_send_recovery", "tenant_archive_purge", "orphan_integrity_scan", "storage_migration_process":
		return true
	default:
		return false
	}
}

func validateCronInvocationScope(tenantId, invokeTarget string) error {
	if bizctx.NormalizeTenantID(tenantId) != "default" && isGlobalCronFunc(strings.TrimSpace(invokeTarget)) {
		return inputerror.New(consts.CodeNoPermission, "cron.platform_task_forbidden")
	}
	return nil
}

// ---- 内置任务 ----

// cleanExpiredLogs 按系统配置清理过期日志
func cleanExpiredLogs(ctx context.Context) error {
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		scope := scope
		if err := tenancy.Service().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			var (
				operCutoff        = retentionCutoffTx(ctx, tx, scope.Id, "audit.operLog.retentionDays", 180)
				loginCutoff       = retentionCutoffTx(ctx, tx, scope.Id, "audit.loginLog.retentionDays", 180)
				memberLoginCutoff = retentionCutoffTx(ctx, tx, scope.Id, "audit.memberLoginLog.retentionDays", 180)
				smsSendCutoff     = retentionCutoffTx(ctx, tx, scope.Id, "audit.smsSendLog.retentionDays", 180)
			)
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_log", "created_at", scope.Id, operCutoff); err != nil {
				return inputerror.Wrap(err, "cron.clean_oper_log_failed")
			}
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_login_log", "login_time", scope.Id, loginCutoff); err != nil {
				return inputerror.Wrap(err, "cron.clean_login_log_failed")
			}
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "tenant_member_login_log", "created_at", scope.Id, memberLoginCutoff); err != nil {
				return inputerror.Wrap(err, "cron.clean_member_login_log_failed")
			}
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sms_send_log", "created_at", scope.Id, smsSendCutoff); err != nil {
				return inputerror.Wrap(err, "cron.clean_sms_log_failed")
			}
			return nil
		}); err != nil {
			return err
		}
	}

	return nil
}

func retentionCutoffTx(ctx context.Context, tx gdb.TX, tenantId, key string, fallbackDays int) time.Time {
	days := retentionDays(key, systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, key, fallbackDays), fallbackDays)
	return time.Now().AddDate(0, 0, -days)
}

// retentionDays 返回清理时实际用的保留天数：没设置时用 fallbackDays，低于配置下限时按下限算。存着的值不一定经过设置页校验
// （例如从备份恢复回来的旧配置），不能让它把还在保留期内的日志删掉。
func retentionDays(key string, stored, fallbackDays int) int {
	days := stored
	if days <= 0 {
		days = fallbackDays
	}
	if def, ok := systemconfig.DefinitionFor(key); ok && int64(days) < def.Min {
		days = int(def.Min)
	}
	return days
}
