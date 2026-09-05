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
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcron"
	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/security/safelog"
	"vogo/utility"
)

// CronFunc 定时任务函数签名
type CronFunc func(ctx context.Context, tx gdb.TX) error

type sCronEngine struct {
	mu       sync.RWMutex
	registry map[string]CronFunc // 函数注册表
	running  map[string]string   // 运行中任务: tenantId:taskId -> gcron entry name
}

var cronEngineService = &sCronEngine{
	registry: make(map[string]CronFunc),
	running:  make(map[string]string),
}

func CronEngine() *sCronEngine {
	return cronEngineService
}

// Register 注册任务函数
func (s *sCronEngine) Register(name string, fn CronFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.registry[name] = fn
}

// Start 服务启动时加载所有已启用的定时任务
func (s *sCronEngine) Start(ctx context.Context) error {
	for name, fn := range builtInCronFuncs() {
		s.Register(name, fn)
	}

	tasks, err := s.loadEnabledTasks(ctx)
	if err != nil {
		return err
	}

	for _, task := range tasks {
		if err := s.addTaskInternal(ctx, task.TenantId, task.Id, task.Name, task.InvokeTarget, task.CronExpression, task.Concurrent, task.MisfirePolicy); err != nil {
			g.Log().Errorf(ctx, "加载定时任务 [%s] 失败 error=%s", task.Name, safelog.DiagnosticError(err))
		}
	}

	g.Log().Infof(ctx, "定时任务引擎启动完成，已加载 %d 个任务", len(tasks))
	return nil
}

func builtInCronFuncs() map[string]CronFunc {
	return map[string]CronFunc{
		"cleanExpiredLogs":        func(ctx context.Context, _ gdb.TX) error { return cleanExpiredLogs(ctx) },
		"refreshConfigCache":      func(ctx context.Context, _ gdb.TX) error { return refreshConfigCache(ctx) },
		"tenant_expire_check":     func(ctx context.Context, _ gdb.TX) error { return TenantCron().CheckExpire(ctx) },
		"tenant_expire_notify":    func(ctx context.Context, _ gdb.TX) error { return TenantCron().NotifyExpiring(ctx) },
		"attachment_delete_queue": func(ctx context.Context, _ gdb.TX) error { return Attachment().ProcessDeleteQueue(ctx) },
		"monitor_collect":         func(ctx context.Context, _ gdb.TX) error { return collectHostSamplesCron(ctx) },
		"monitor_alert_evaluate":  func(ctx context.Context, _ gdb.TX) error { return evaluateMonitorAlertsCron(ctx) },
		"export_task_process":     func(ctx context.Context, _ gdb.TX) error { return processExportTasksCron(ctx) },
		"ops_retention_cleanup":   func(ctx context.Context, _ gdb.TX) error { return cleanupOperationsRetentionCron(ctx) },
		"sms_send_recovery":       func(ctx context.Context, _ gdb.TX) error { return recoverStaleSmsSendsCron(ctx) },
		"tenant_archive_purge":    func(ctx context.Context, _ gdb.TX) error { return purgeArchivedTenantsCron(ctx) },
		"orphan_integrity_scan":   func(ctx context.Context, _ gdb.TX) error { return scanOrphanDataCron(ctx) },
	}
}

type cronTaskRow struct {
	TenantId       string `json:"tenant_id"`
	Id             int64  `json:"id"`
	Name           string `json:"name"`
	InvokeTarget   string `json:"invoke_target"`
	CronExpression string `json:"cron_expression"`
	MisfirePolicy  int    `json:"misfire_policy"`
	Concurrent     bool   `json:"concurrent"`
}

func (s *sCronEngine) loadEnabledTasks(ctx context.Context) ([]cronTaskRow, error) {
	scopes, err := Tenant().listTenantScopes(ctx, true)
	if err != nil {
		return nil, err
	}

	var tasks []cronTaskRow
	for _, scope := range scopes {
		scope := scope
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			var tenantTasks []cronTaskRow
			err := tx.Ctx(ctx).Raw(
				"SELECT tenant_id, id, name, invoke_target, cron_expression, misfire_policy, concurrent FROM sys_cron WHERE tenant_id = $1 AND status = 1 AND deleted_at IS NULL",
				scope.Id,
			).Scan(&tenantTasks)
			if err != nil {
				return err
			}
			tasks = append(tasks, tenantTasks...)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if tasks == nil {
		tasks = []cronTaskRow{}
	}
	return tasks, nil
}

func (s *sCronEngine) addTaskInternal(ctx context.Context, tenantId string, taskId int64, name, invokeTarget, cronExpression string, concurrent bool, misfirePolicy int) error {
	if err := validateCronInvocationScope(tenantId, invokeTarget); err != nil {
		return err
	}
	s.mu.RLock()
	fn, ok := s.registry[invokeTarget]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("未注册的任务函数: %s", invokeTarget)
	}

	taskKey := cronTaskKey(tenantId, taskId)
	entryName := fmt.Sprintf("cron_task_%s_%d", tenantId, taskId)

	var err error
	if concurrent {
		_, err = gcron.Add(ctx, cronExpression, func(ctx context.Context) {
			s.executeTask(ctx, tenantId, name, invokeTarget, fn, concurrent)
		}, entryName)
	} else {
		_, err = gcron.AddSingleton(ctx, cronExpression, func(ctx context.Context) {
			s.executeTask(ctx, tenantId, name, invokeTarget, fn, concurrent)
		}, entryName)
	}
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.running[taskKey] = entryName
	s.mu.Unlock()

	g.Log().Infof(ctx, "定时任务 [%s] 已注册，cron: %s", name, cronExpression)

	// misfire_policy=1 时立即执行一次
	if misfirePolicy == 1 {
		go s.executeTask(gctx.New(), tenantId, name, invokeTarget, fn, concurrent)
	}

	return nil
}

// ValidateTask validates both the registered handler and the GoFrame cron
// expression without mutating the live scheduler.
func (s *sCronEngine) ValidateTask(ctx context.Context, invokeTarget, cronExpression string) error {
	s.mu.RLock()
	_, ok := s.registry[invokeTarget]
	s.mu.RUnlock()
	if !ok {
		_, ok = builtInCronFuncs()[invokeTarget]
	}
	if !ok {
		return fmt.Errorf("未注册的任务函数: %s", invokeTarget)
	}
	validator := gcron.New()
	entry, err := validator.Add(ctx, cronExpression, func(context.Context) {}, "validation")
	if entry != nil {
		validator.Remove(entry.Name)
	}
	validator.Close()
	return err
}

func (s *sCronEngine) executeTask(ctx context.Context, tenantId, name, invokeTarget string, fn CronFunc, concurrent bool) {
	if err := s.executeRegisteredTask(ctx, tenantId, name, invokeTarget, fn, 0); err != nil {
		g.Log().Errorf(ctx, "定时任务 [%s] 执行失败 error=%s", name, safelog.DiagnosticError(err))
	}
}

func (s *sCronEngine) executeRegisteredTask(ctx context.Context, tenantId, name, invokeTarget string, fn CronFunc, retryOf int64) (runErr error) {
	start := time.Now()
	lockKey := cronLockKey(tenantId, invokeTarget)
	lockOwner, acquired, err := tryAcquireCronLock(ctx, lockKey, 30*time.Minute)
	if err != nil {
		return fmt.Errorf("获取分布式锁失败: %w", err)
	}
	if !acquired {
		return fmt.Errorf("任务正在其他实例执行")
	}
	defer func() {
		if err := releaseCronLock(ctx, lockKey, lockOwner); err != nil {
			g.Log().Warningf(ctx, "定时任务 [%s] 释放分布式锁失败 error=%s", name, safelog.DiagnosticError(err))
		}
	}()

	logId, logErr := recordCronStart(ctx, tenantId, name, invokeTarget, start, retryOf)
	if logErr != nil {
		g.Log().Warningf(ctx, "定时任务 [%s] 写入开始日志失败 error=%s", name, safelog.DiagnosticError(logErr))
	}

	// recover panic
	defer func() {
		if r := recover(); r != nil {
			runErr = fmt.Errorf("panic: %v", r)
			if logId > 0 {
				_ = recordCronFinish(ctx, tenantId, logId, 2, safelog.DiagnosticError(runErr), time.Since(start))
			}
			g.Log().Errorf(ctx, "定时任务 [%s] panic error=%s", name, safelog.DiagnosticError(runErr))
		}
	}()

	if isGlobalCronFunc(invokeTarget) {
		runErr = fn(ctx, nil)
	} else {
		runErr = Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
			return fn(ctx, tx)
		})
	}
	duration := time.Since(start)
	status := 1
	errText := ""

	if runErr != nil {
		status = 2
		errText = safelog.DiagnosticError(runErr)
		g.Log().Errorf(ctx, "定时任务 [%s] 执行失败，耗时 %v error=%s", name, duration, safelog.DiagnosticError(runErr))
	} else {
		g.Log().Infof(ctx, "定时任务 [%s] 执行成功，耗时 %v", name, duration)
	}
	if logId > 0 {
		if err := recordCronFinish(ctx, tenantId, logId, status, errText, duration); err != nil {
			g.Log().Warningf(ctx, "定时任务 [%s] 写入结束日志失败 error=%s", name, safelog.DiagnosticError(err))
		}
	}
	return runErr
}

// AddTask 添加一个调度任务
func (s *sCronEngine) AddTask(ctx context.Context, taskId int64, name, invokeTarget, cronExpression string, concurrent bool) error {
	return s.addTaskInternal(ctx, tenantIdFromContext(ctx), taskId, name, invokeTarget, cronExpression, concurrent, 0)
}

// RemoveTask 移除一个调度任务
func (s *sCronEngine) RemoveTask(ctx context.Context, taskId int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	taskKey := cronTaskKey(tenantIdFromContext(ctx), taskId)
	if entryName, ok := s.running[taskKey]; ok {
		gcron.Remove(entryName)
		delete(s.running, taskKey)
	}
}

func (s *sCronEngine) RunInvokeTarget(ctx context.Context, tenantId, invokeTarget string) error {
	invokeTarget = strings.TrimSpace(invokeTarget)
	if invokeTarget == "" {
		return fmt.Errorf("定时任务执行目标不能为空")
	}
	if err := validateCronInvocationScope(tenantId, invokeTarget); err != nil {
		return err
	}
	s.mu.RLock()
	fn, ok := s.registry[invokeTarget]
	s.mu.RUnlock()
	if !ok {
		if builtIn, exists := builtInCronFuncs()[invokeTarget]; exists {
			fn = builtIn
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("未注册的任务函数: %s", invokeTarget)
	}
	if isGlobalCronFunc(invokeTarget) {
		return fn(ctx, nil)
	}
	return Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return fn(ctx, tx)
	})
}

func (s *sCronEngine) RunTaskNow(ctx context.Context, tenantId, name, invokeTarget string, retryOf int64) error {
	invokeTarget = strings.TrimSpace(invokeTarget)
	if invokeTarget == "" {
		return fmt.Errorf("定时任务执行目标不能为空")
	}
	if err := validateCronInvocationScope(tenantId, invokeTarget); err != nil {
		return err
	}
	s.mu.RLock()
	fn, ok := s.registry[invokeTarget]
	s.mu.RUnlock()
	if !ok {
		fn, ok = builtInCronFuncs()[invokeTarget]
	}
	if !ok {
		return fmt.Errorf("未注册的任务函数: %s", invokeTarget)
	}
	return s.executeRegisteredTask(ctx, tenantId, name, invokeTarget, fn, retryOf)
}

func cronTaskKey(tenantId string, taskId int64) string {
	return fmt.Sprintf("%s:%d", normalizeTenantId(tenantId), taskId)
}

func cronLockKey(tenantId, invokeTarget string) string {
	return fmt.Sprintf("%s:%s", normalizeTenantId(tenantId), invokeTarget)
}

func tryAcquireCronLock(ctx context.Context, lockKey string, ttl time.Duration) (string, bool, error) {
	owner := fmt.Sprintf("%d", utility.GenID())
	expiresAt := time.Now().Add(ttl)
	result, err := g.DB().Ctx(ctx).Exec(ctx, cronLockAcquireSQL(), lockKey, owner, expiresAt)
	if err != nil {
		return "", false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return "", false, err
	}
	return owner, affected > 0, nil
}

func cronLockAcquireSQL() string {
	return `
		INSERT INTO public.cron_distributed_lock (lock_key, owner, expires_at, updated_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (lock_key)
		DO UPDATE SET owner = EXCLUDED.owner,
		              expires_at = EXCLUDED.expires_at,
		              updated_at = NOW()
		 WHERE public.cron_distributed_lock.expires_at < NOW()
		    OR public.cron_distributed_lock.owner = EXCLUDED.owner
	`
}

func releaseCronLock(ctx context.Context, lockKey, owner string) error {
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`DELETE FROM public.cron_distributed_lock WHERE lock_key = $1 AND owner = $2`,
		lockKey, owner,
	)
	return err
}

func recordCronStart(ctx context.Context, tenantId, name, invokeTarget string, startedAt time.Time, retryOf int64) (int64, error) {
	id := utility.GenID()
	err := Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO sys_cron_log (id, tenant_id, task_name, invoke_target, status, started_at, retry_of)
			 VALUES ($1, $2, $3, $4, 0, $5, $6)`,
			id, normalizeTenantId(tenantId), name, invokeTarget, startedAt, retryOf,
		)
		return err
	})
	return id, err
}

func recordCronFinish(ctx context.Context, tenantId string, logId int64, status int, errText string, duration time.Duration) error {
	return Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE sys_cron_log
			    SET status=$1, error=$2, duration=$3, finished_at=$4
			  WHERE id=$5 AND tenant_id=$6`,
			status, errText, int(duration.Milliseconds()), time.Now(), logId, normalizeTenantId(tenantId),
		)
		return err
	})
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
			if err := deleteTenantRetentionBatchesTx(ctx, tx, "sys_cron_log", "started_at", scope.Id, cronCutoff); err != nil {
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
	days := Config().RuntimeIntForTenantTx(ctx, tx, tenantId, key, "", fallbackDays)
	if days <= 0 {
		days = fallbackDays
	}
	return time.Now().AddDate(0, 0, -days)
}

// refreshConfigCache 刷新操作日志模块配置缓存
func refreshConfigCache(ctx context.Context) error {
	return LogConfig().Refresh(ctx)
}
