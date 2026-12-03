package cron

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/inputerror"
	monitorservice "vogo/internal/service/monitor"
	systemservice "vogo/internal/service/system"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/service/system/exporttask"
	tenantservice "vogo/internal/service/tenant"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/tenancy"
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
		"attachment_delete_queue":   systemservice.Attachment().ProcessDeleteQueue,
		"monitor_collect":           monitorservice.CollectHostSamplesCron,
		"monitor_alert_evaluate":    monitorservice.EvaluateMonitorAlertsCron,
		"export_task_process":       exporttask.ProcessExportTasksCron,
		"ops_retention_cleanup":     cleanupOperationsRetention,
		"sms_send_recovery":         systemservice.RecoverStaleSmsSendsCron,
		"tenant_archive_purge":      systemservice.PurgeArchivedTenantsCron,
		"orphan_integrity_scan":     systemservice.ScanOrphanDataCron,
		"storage_migration_process": systemservice.ProcessStorageMigrationsCron,
	}
}

// cleanupOperationsRetention 是每小时的运维历史数据清理，顺带删除过了保留期的租户数据导出文件；
// 两部分互不影响，最后汇总报错。
func cleanupOperationsRetention(ctx context.Context) error {
	return errors.Join(exporttask.CleanupOperationsRetentionCron(ctx), tenantbackup.TenantDataExport().CleanupExpired(ctx))
}

// ValidateTask 表达式和调用目标都是使用者能改正的输入，返回明确提示而不是内部错误。
func (s *sCronEngine) ValidateTask(_ context.Context, invokeTarget, expression string) error {
	if _, ok := s.handler(strings.TrimSpace(invokeTarget)); !ok {
		return inputerror.Invalid(fmt.Sprintf("未注册的任务函数: %s", invokeTarget))
	}
	if _, _, err := planCronSchedule(expression, 0, time.Time{}, time.Now()); err != nil {
		return inputerror.Invalid(err.Error())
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
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "当前租户无权执行平台级定时任务")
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
			if err := systemservice.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_log", "created_at", scope.Id, operCutoff); err != nil {
				return fmt.Errorf("清理操作日志失败: %w", err)
			}
			if err := systemservice.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_login_log", "login_time", scope.Id, loginCutoff); err != nil {
				return fmt.Errorf("清理登录日志失败: %w", err)
			}
			if err := systemservice.DeleteTenantRetentionBatchesTx(ctx, tx, "tenant_member_login_log", "created_at", scope.Id, memberLoginCutoff); err != nil {
				return fmt.Errorf("清理会员登录日志失败: %w", err)
			}
			if err := systemservice.DeleteTenantRetentionBatchesTx(ctx, tx, "sms_send_log", "created_at", scope.Id, smsSendCutoff); err != nil {
				return fmt.Errorf("清理短信发送日志失败: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}

	if err := systemservice.Audit().CleanBefore(ctx, time.Now().AddDate(0, 0, -180)); err != nil {
		return fmt.Errorf("清理平台审计日志失败: %w", err)
	}

	return nil
}

func retentionCutoffTx(ctx context.Context, tx gdb.TX, tenantId, key string, fallbackDays int) time.Time {
	days := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, key, fallbackDays)
	if days <= 0 {
		days = fallbackDays
	}
	return time.Now().AddDate(0, 0, -days)
}
