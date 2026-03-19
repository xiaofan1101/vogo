package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcron"
	"github.com/gogf/gf/v2/os/gctx"
)

// CronFunc 定时任务函数签名
type CronFunc func(ctx context.Context) error

type sCronEngine struct {
	mu       sync.RWMutex
	registry map[string]CronFunc // 函数注册表
	running  map[int64]string    // 运行中任务: taskId -> gcron entry name
}

var cronEngineService = &sCronEngine{
	registry: make(map[string]CronFunc),
	running:  make(map[int64]string),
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

	// 从数据库加载已启用的任务
	var tasks []struct {
		Id             int64  `json:"id"`
		Name           string `json:"name"`
		InvokeTarget   string `json:"invoke_target"`
		CronExpression string `json:"cron_expression"`
		MisfirePolicy  int    `json:"misfire_policy"`
		Concurrent     bool   `json:"concurrent"`
	}

	err := g.DB().Ctx(ctx).Raw(
		"SELECT id, name, invoke_target, cron_expression, misfire_policy, concurrent FROM shared.sys_cron WHERE status = 1 AND deleted_at IS NULL",
	).Scan(&tasks)
	if err != nil {
		return err
	}

	for _, task := range tasks {
		if err := s.addTaskInternal(ctx, task.Id, task.Name, task.InvokeTarget, task.CronExpression, task.Concurrent, task.MisfirePolicy); err != nil {
			g.Log().Errorf(ctx, "加载定时任务 [%s] 失败: %v", task.Name, err)
		}
	}

	g.Log().Infof(ctx, "定时任务引擎启动完成，已加载 %d 个任务", len(tasks))
	return nil
}

func (s *sCronEngine) addTaskInternal(ctx context.Context, taskId int64, name, invokeTarget, cronExpression string, concurrent bool, misfirePolicy int) error {
	s.mu.RLock()
	fn, ok := s.registry[invokeTarget]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("未注册的任务函数: %s", invokeTarget)
	}

	entryName := fmt.Sprintf("cron_task_%d", taskId)

	var err error
	if concurrent {
		_, err = gcron.Add(ctx, cronExpression, func(ctx context.Context) {
			s.executeTask(ctx, name, invokeTarget, fn, concurrent)
		}, entryName)
	} else {
		_, err = gcron.AddSingleton(ctx, cronExpression, func(ctx context.Context) {
			s.executeTask(ctx, name, invokeTarget, fn, concurrent)
		}, entryName)
	}
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.running[taskId] = entryName
	s.mu.Unlock()

	g.Log().Infof(ctx, "定时任务 [%s] 已注册，cron: %s", name, cronExpression)

	// misfire_policy=1 时立即执行一次
	if misfirePolicy == 1 {
		go s.executeTask(gctx.New(), name, invokeTarget, fn, concurrent)
	}

	return nil
}

func (s *sCronEngine) executeTask(ctx context.Context, name, invokeTarget string, fn CronFunc, concurrent bool) {
	start := time.Now()

	// recover panic
	defer func() {
		if r := recover(); r != nil {
			g.Log().Errorf(ctx, "定时任务 [%s] panic: %v", name, r)
		}
	}()

	err := fn(ctx)
	duration := time.Since(start)

	if err != nil {
		g.Log().Errorf(ctx, "定时任务 [%s] 执行失败，耗时 %v: %v", name, duration, err)
	} else {
		g.Log().Infof(ctx, "定时任务 [%s] 执行成功，耗时 %v", name, duration)
	}
}

// AddTask 添加一个调度任务
func (s *sCronEngine) AddTask(ctx context.Context, taskId int64, name, invokeTarget, cronExpression string, concurrent bool) error {
	return s.addTaskInternal(ctx, taskId, name, invokeTarget, cronExpression, concurrent, 0)
}

// RemoveTask 移除一个调度任务
func (s *sCronEngine) RemoveTask(taskId int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entryName, ok := s.running[taskId]; ok {
		gcron.Remove(entryName)
		delete(s.running, taskId)
	}
}

// ---- 内置任务 ----

// cleanExpiredLogs 清理 30 天前的操作日志和登录日志
func cleanExpiredLogs(ctx context.Context) error {
	cutoff := time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")

	_, err := g.DB().Ctx(ctx).Exec(ctx, "DELETE FROM shared.sys_log WHERE created_at < $1", cutoff)
	if err != nil {
		return fmt.Errorf("清理操作日志失败: %w", err)
	}

	_, err = g.DB().Ctx(ctx).Exec(ctx, "DELETE FROM shared.sys_login_log WHERE created_at < $1", cutoff)
	if err != nil {
		return fmt.Errorf("清理登录日志失败: %w", err)
	}

	return nil
}

// refreshConfigCache 刷新操作日志模块配置缓存
func refreshConfigCache(ctx context.Context) error {
	return LogConfig().Refresh(ctx)
}
