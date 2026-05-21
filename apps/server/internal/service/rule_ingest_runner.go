package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

const (
	ruleIngestRunnerRefresh = 30 * time.Second
	ruleKafkaWorkerBackoff  = time.Second
)

type ruleIngestRunnerTask struct {
	cancel    context.CancelFunc
	signature string
}

type sRuleIngestRunner struct {
	mu          sync.Mutex
	running     map[int64]ruleIngestRunnerTask
	started     bool
	baseCtx     context.Context
	refreshFunc func(context.Context)
}

var ruleIngestRunnerService = &sRuleIngestRunner{
	running: make(map[int64]ruleIngestRunnerTask),
}

func RuleIngestRunner() *sRuleIngestRunner {
	return ruleIngestRunnerService
}

func (s *sRuleIngestRunner) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return nil
	}
	s.started = true
	s.baseCtx = ctx
	s.mu.Unlock()

	go s.loop(ctx)
	g.Log().Info(ctx, "规则接入任务 Runner 已启动")
	return nil
}

func (s *sRuleIngestRunner) loop(ctx context.Context) {
	s.runRefresh(ctx)
	ticker := time.NewTicker(ruleIngestRunnerRefresh)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			s.stopAll()
			return
		case <-ticker.C:
			s.runRefresh(ctx)
		}
	}
}

func (s *sRuleIngestRunner) RefreshNow(ctx context.Context) {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return
	}
	refreshCtx := s.baseCtx
	if refreshCtx == nil {
		refreshCtx = ctx
	}
	s.mu.Unlock()

	s.runRefresh(refreshCtx)
}

func (s *sRuleIngestRunner) runRefresh(ctx context.Context) {
	if s.refreshFunc != nil {
		s.refreshFunc(ctx)
		return
	}
	s.refresh(ctx)
}

func (s *sRuleIngestRunner) refresh(ctx context.Context) {
	tasks, err := Rule().loadKafkaIngestTasks(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "刷新 Kafka 接入任务失败: %v", err)
		return
	}
	active := make(map[int64]ruleDataSourceRow, len(tasks))
	for _, task := range tasks {
		active[task.TaskId] = task
	}

	s.mu.Lock()
	for taskId, running := range s.running {
		task, ok := active[taskId]
		if !ok || running.signature != ruleIngestTaskSignature(task) {
			running.cancel()
			delete(s.running, taskId)
		}
	}
	for taskId, task := range active {
		if _, ok := s.running[taskId]; ok {
			continue
		}
		taskCtx, cancel := context.WithCancel(ctx)
		s.running[taskId] = ruleIngestRunnerTask{cancel: cancel, signature: ruleIngestTaskSignature(task)}
		go s.runKafkaTask(taskCtx, task)
	}
	s.mu.Unlock()
}

func (s *sRuleIngestRunner) runKafkaTask(ctx context.Context, task ruleDataSourceRow) {
	g.Log().Infof(ctx, "Kafka 接入任务 [%s/%s] 已启动", task.TenantId, task.TaskCode)
	for {
		select {
		case <-ctx.Done():
			g.Log().Infof(ctx, "Kafka 接入任务 [%s/%s] 已停止", task.TenantId, task.TaskCode)
			return
		default:
		}
		err := Rule().processDataSource(ctx, task)
		if err != nil && ctx.Err() == nil {
			g.Log().Errorf(ctx, "Kafka 接入任务 [%s/%s] 消费失败: %v", task.TenantId, task.TaskCode, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(ruleKafkaWorkerBackoff):
		}
	}
}

func (s *sRuleIngestRunner) stopAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for taskId, task := range s.running {
		task.cancel()
		delete(s.running, taskId)
	}
	s.started = false
	s.baseCtx = nil
}

func (s *sRule) loadKafkaIngestTasks(ctx context.Context) ([]ruleDataSourceRow, error) {
	scopes, err := Tenant().listTenantScopes(ctx, true)
	if err != nil {
		return nil, err
	}
	tasks := make([]ruleDataSourceRow, 0)
	for _, scope := range scopes {
		scope := scope
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context) error {
			var tenantTasks []ruleDataSourceRow
			err := g.DB().Ctx(ctx).Raw(`
				SELECT s.id, t.tenant_id, t.id AS task_id, t.code AS task_code,
				       s.code, s.source_type, t.event_type, s.config::text AS config, t.config::text AS task_config,
				       t.clean_enabled, t.clean_config::text AS clean_config, t.clean_error_policy, t.dispatch_config::text AS dispatch_config
				  FROM sys_rule_ingest_task t
				  INNER JOIN sys_rule_data_source s ON s.id=t.source_id AND s.tenant_id=t.tenant_id AND s.status=1 AND s.deleted_at IS NULL
				 WHERE t.tenant_id=$1 AND t.status=1 AND t.deleted_at IS NULL
				   AND s.source_type='kafka'
				 ORDER BY t.id ASC`, scope.Id).Scan(&tenantTasks)
			if err != nil {
				return err
			}
			tasks = append(tasks, tenantTasks...)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return tasks, nil
}

func ruleIngestTaskSignature(task ruleDataSourceRow) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%t|%s|%s|%s",
		task.TenantId, task.SourceType, task.EventType, task.Code, task.Config, task.TaskConfig,
		task.CleanEnabled, task.CleanConfig, task.CleanErrorPolicy, task.DispatchConfig,
	)
}
