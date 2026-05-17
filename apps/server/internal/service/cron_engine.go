package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcron"
	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/consts"
)

// CronFunc 定时任务函数签名
type CronFunc func(ctx context.Context) error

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
	// 注册内置任务
	s.Register("cleanExpiredLogs", cleanExpiredLogs)
	s.Register("refreshConfigCache", refreshConfigCache)
	s.Register("tenant_expire_check", TenantCron().CheckExpire)
	s.Register("tenant_expire_notify", TenantCron().NotifyExpiring)

	tasks, err := s.loadEnabledTasks(ctx)
	if err != nil {
		return err
	}

	for _, task := range tasks {
		if err := s.addTaskInternal(ctx, task.TenantId, task.Id, task.Name, task.InvokeTarget, task.CronExpression, task.Concurrent, task.MisfirePolicy); err != nil {
			g.Log().Errorf(ctx, "加载定时任务 [%s] 失败: %v", task.Name, err)
		}
	}

	g.Log().Infof(ctx, "定时任务引擎启动完成，已加载 %d 个任务", len(tasks))
	return nil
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
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context) error {
			var tenantTasks []cronTaskRow
			err := g.DB().Ctx(ctx).Raw(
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

func (s *sCronEngine) executeTask(ctx context.Context, tenantId, name, invokeTarget string, fn CronFunc, concurrent bool) {
	start := time.Now()

	// recover panic
	defer func() {
		if r := recover(); r != nil {
			g.Log().Errorf(ctx, "定时任务 [%s] panic: %v", name, r)
		}
	}()

	var err error
	if isGlobalCronFunc(invokeTarget) {
		err = fn(ctx)
	} else {
		err = Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context) error {
			return fn(ctx)
		})
	}
	duration := time.Since(start)

	if err != nil {
		g.Log().Errorf(ctx, "定时任务 [%s] 执行失败，耗时 %v: %v", name, duration, err)
	} else {
		g.Log().Infof(ctx, "定时任务 [%s] 执行成功，耗时 %v", name, duration)
	}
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

func cronTaskKey(tenantId string, taskId int64) string {
	return fmt.Sprintf("%s:%d", normalizeTenantId(tenantId), taskId)
}

func tenantIdFromContext(ctx context.Context) string {
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		if v := r.GetCtxVar(consts.CtxKeyTenantId); !v.IsEmpty() {
			return v.String()
		}
	}
	return "default"
}

func isGlobalCronFunc(invokeTarget string) bool {
	switch invokeTarget {
	case "cleanExpiredLogs", "refreshConfigCache", "tenant_expire_check", "tenant_expire_notify":
		return true
	default:
		return false
	}
}

// ---- 内置任务 ----

// cleanExpiredLogs 清理 30 天前的操作日志和登录日志
func cleanExpiredLogs(ctx context.Context) error {
	cutoff := time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")

	scopes, err := Tenant().listTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		scope := scope
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context) error {
			_, err := g.DB().Ctx(ctx).Exec(ctx, "DELETE FROM sys_log WHERE created_at < $1", cutoff)
			if err != nil {
				return fmt.Errorf("清理操作日志失败: %w", err)
			}

			_, err = g.DB().Ctx(ctx).Exec(ctx, "DELETE FROM sys_login_log WHERE login_time < $1", cutoff)
			if err != nil {
				return fmt.Errorf("清理登录日志失败: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}

	return nil
}

// refreshConfigCache 刷新操作日志模块配置缓存
func refreshConfigCache(ctx context.Context) error {
	return LogConfig().Refresh(ctx)
}
