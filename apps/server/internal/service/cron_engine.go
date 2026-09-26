package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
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
		"cleanExpiredLogs":        cleanExpiredLogs,
		"refreshConfigCache":      refreshConfigCache,
		"tenant_expire_check":     TenantCron().CheckExpire,
		"tenant_expire_notify":    TenantCron().NotifyExpiring,
		"attachment_delete_queue": Attachment().ProcessDeleteQueue,
		"monitor_collect":         collectHostSamplesCron,
		"monitor_alert_evaluate":  evaluateMonitorAlertsCron,
		"export_task_process":     processExportTasksCron,
		"ops_retention_cleanup":   cleanupOperationsRetentionCron,
		"sms_send_recovery":       recoverStaleSmsSendsCron,
		"tenant_archive_purge":    purgeArchivedTenantsCron,
		"orphan_integrity_scan":   scanOrphanDataCron,
	}
}

func (s *sCronEngine) ValidateTask(_ context.Context, invokeTarget, expression string) error {
	if _, ok := s.handler(strings.TrimSpace(invokeTarget)); !ok {
		return fmt.Errorf("未注册的任务函数: %s", invokeTarget)
	}
	_, _, err := planCronSchedule(expression, 0, time.Time{}, time.Now())
	return err
}

func tenantIdFromContext(ctx context.Context) string {
	if tenantId := bizctx.TenantID(ctx); tenantId != "" {
		return tenantId
	}
	return "default"
}

func isGlobalCronFunc(invokeTarget string) bool {
	switch invokeTarget {
	case "cleanExpiredLogs", "refreshConfigCache", "tenant_expire_check", "tenant_expire_notify", "attachment_delete_queue", "monitor_collect", "monitor_alert_evaluate", "export_task_process", "ops_retention_cleanup", "sms_send_recovery", "tenant_archive_purge", "orphan_integrity_scan":
		return true
	default:
		return false
	}
}

func validateCronInvocationScope(tenantId, invokeTarget string) error {
	if normalizeTenantId(tenantId) != "default" && isGlobalCronFunc(strings.TrimSpace(invokeTarget)) {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "当前租户无权执行平台级定时任务")
	}
	return nil
}

// ---- 内置任务 ----

// cleanExpiredLogs 按系统配置清理过期日志
func cleanExpiredLogs(ctx context.Context) error {
	scopes, err := Tenant().listTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		scope := scope
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			var (
				operCutoff        = retentionCutoffTx(ctx, tx, scope.Id, "audit.operLog.retentionDays", 180)
				loginCutoff       = retentionCutoffTx(ctx, tx, scope.Id, "audit.loginLog.retentionDays", 180)
				cronCutoff        = retentionCutoffTx(ctx, tx, scope.Id, "audit.cronLog.retentionDays", 180)
				memberLoginCutoff = retentionCutoffTx(ctx, tx, scope.Id, "audit.memberLoginLog.retentionDays", 180)
				smsSendCutoff     = retentionCutoffTx(ctx, tx, scope.Id, "audit.smsSendLog.retentionDays", 180)
			)
			if err := deleteTenantRetentionBatchesTx(ctx, tx, "sys_log", "created_at", scope.Id, operCutoff); err != nil {
				return fmt.Errorf("清理操作日志失败: %w", err)
			}
			if err := deleteTenantRetentionBatchesTx(ctx, tx, "sys_login_log", "login_time", scope.Id, loginCutoff); err != nil {
				return fmt.Errorf("清理登录日志失败: %w", err)
			}
			if err := deleteTenantRetentionBatchesTx(ctx, tx, "sys_cron_log", "created_at", scope.Id, cronCutoff); err != nil {
				return fmt.Errorf("清理定时任务日志失败: %w", err)
			}
			if err := deleteTenantRetentionBatchesTx(ctx, tx, "tenant_member_login_log", "created_at", scope.Id, memberLoginCutoff); err != nil {
				return fmt.Errorf("清理会员登录日志失败: %w", err)
			}
			if err := deleteTenantRetentionBatchesTx(ctx, tx, "sms_send_log", "created_at", scope.Id, smsSendCutoff); err != nil {
				return fmt.Errorf("清理短信发送日志失败: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}

	if err := Audit().CleanBefore(ctx, time.Now().AddDate(0, 0, -180)); err != nil {
		return fmt.Errorf("清理平台审计日志失败: %w", err)
	}

	return nil
}

func retentionCutoffTx(ctx context.Context, tx gdb.TX, tenantId, key string, fallbackDays int) time.Time {
	days := Config().RuntimeIntForTenantTx(ctx, tx, tenantId, key, fallbackDays)
	if days <= 0 {
		days = fallbackDays
	}
	return time.Now().AddDate(0, 0, -days)
}

// refreshConfigCache 刷新操作日志模块配置缓存
func refreshConfigCache(ctx context.Context) error {
	return LogConfig().Refresh(ctx)
}
