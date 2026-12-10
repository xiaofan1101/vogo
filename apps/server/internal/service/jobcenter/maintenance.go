package jobcenter

import (
	"context"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	systemconfig "vogo/internal/service/system/config"
)

// cleanupCategoryTimeBudget 是一次维护运行中，单个租户每类数据（日志块、告警事件、执行）分批清理可用的时间。
// 每批是独立的短事务；一批删满 BatchSize 行就继续下一批，直到删不满（已没有过期数据）、上下文取消或用完预算。
//
// 最大产生速度 ≤ 清理速度的推算（单个租户，默认间隔 10 分钟、每批 1000 行）：
//   - 新建执行受速率配额约束，每分钟最多 maxTenantExecutionsPerWindow=600 个，含 discard_later 跳过、
//     cover_early 覆盖和父任务依赖触发；自动调度单个任务最小间隔 10 秒（每分钟最多 6 次），600 次相当于 100 个满频任务。
//     一个维护间隔内最多新建 6000 个执行；保留期只把同样的量向后平移，每次运行新过期的执行也最多 6000 个，即 6 批。
//   - 每批的分片和尝试同样有界：分片每分钟最多 maxTenantShardsPerWindow=10000 个，1000 个执行至少跨 1.67 分钟的产生量，
//     约 1.7 万个分片和同样数量的首次尝试。20 秒预算允许每批平均 3.3 秒，一次运行能删完一个间隔的产生量。
//   - 日志块每个尝试累计不超过 maxAttemptLogBytes（每块另计 attemptLogChunkOverheadBytes 开销），
//     执行被清理时连同日志一起删除；日志保留期更短时由日志类别单独分批清理。
//
// 预算用尽仍有积压时记录告警日志，剩余数据留到下一轮；持续出现说明实际删除速度低于上面的假设，需要调大批量或缩短间隔。
const cleanupCategoryTimeBudget = 20 * time.Second

func init() {
	cleanupcatalog.Register("job-center:history", func(ctx context.Context) error {
		config, err := loadMaintenanceRuntimeConfig(ctx)
		if err != nil {
			return err
		}
		alertConfig, err := loadAlertRuntimeConfig(ctx)
		if err != nil {
			return err
		}
		return jobCenter.cleanupJobData(ctx, config, alertConfig.MaxAttempts, time.Now().UTC())
	})
}

// maintenanceRuntimeConfig 是清理任务的运行参数；保留天数在系统参数里按租户维护。
type maintenanceRuntimeConfig struct {
	Interval  time.Duration
	BatchSize int
}

// jobRetention 是租户任务中心历史数据的保留天数。
type jobRetention struct {
	LogDays       int
	ExecutionDays int
	AlertDays     int
}

// executionCleanupDays 是清理执行记录用的保留天数。清理执行记录会连同它的日志一起删，执行记录的保留天数短于日志时
// 按日志的保留天数算：日志谁都删不掉，不能借调短执行记录的保留天数提前删掉日志。
func (r jobRetention) executionCleanupDays() int {
	return max(r.ExecutionDays, r.LogDays)
}

// jobRetentionForTenantTx 读取租户的保留天数：租户没设置时继承平台，且不会超过平台的值；都没有时用定义的默认值。
// 读取失败时返回错误，这一轮跳过该租户，不能按默认天数误删租户想多保留的数据。
func jobRetentionForTenantTx(ctx context.Context, tx gdb.TX, tenantID string) (jobRetention, error) {
	read := func(key string) (int, error) {
		value, ok, err := systemconfig.Config().RuntimeValueForTenantTx(ctx, tx, tenantID, key)
		if err != nil {
			return 0, err
		}
		def, _ := systemconfig.DefinitionFor(key)
		if !ok || def.Validate(value) != nil {
			value = def.Default
		}
		return strconv.Atoi(value)
	}
	var retention jobRetention
	var err error
	if retention.LogDays, err = read(systemconfig.JobLogRetentionDaysKey); err != nil {
		return jobRetention{}, err
	}
	if retention.ExecutionDays, err = read(systemconfig.JobExecutionRetentionDaysKey); err != nil {
		return jobRetention{}, err
	}
	if retention.AlertDays, err = read(systemconfig.JobAlertRetentionDaysKey); err != nil {
		return jobRetention{}, err
	}
	return retention, nil
}

func defaultMaintenanceRuntimeConfig() maintenanceRuntimeConfig {
	return maintenanceRuntimeConfig{
		Interval: 10 * time.Minute, BatchSize: 1000,
	}
}

func loadMaintenanceRuntimeConfig(ctx context.Context) (maintenanceRuntimeConfig, error) {
	defaults := defaultMaintenanceRuntimeConfig()
	read := func(key string, fallback int) int {
		value, _ := g.Cfg().Get(ctx, "jobCenter.cleanup."+key, fallback)
		return value.Int()
	}
	config := maintenanceRuntimeConfig{
		Interval:  time.Duration(read("intervalMinutes", int(defaults.Interval/time.Minute))) * time.Minute,
		BatchSize: read("batchSize", defaults.BatchSize),
	}
	return config, validateMaintenanceRuntimeConfig(config)
}

func validateMaintenanceRuntimeConfig(config maintenanceRuntimeConfig) error {
	if config.Interval < time.Minute || config.Interval > 24*time.Hour {
		return gerror.New("jobCenter.cleanup.intervalMinutes 必须在 1 到 1440 之间")
	}
	if config.BatchSize < 1 || config.BatchSize > 5000 {
		return gerror.New("jobCenter.cleanup.batchSize 必须在 1 到 5000 之间")
	}
	return nil
}

func (s *Service) maintenanceLoop(ctx context.Context, config maintenanceRuntimeConfig, alertMaxAttempts int) {
	ticker := time.NewTicker(config.Interval)
	defer ticker.Stop()
	for {
		if err := s.cleanupJobData(ctx, config, alertMaxAttempts, time.Now().UTC()); err != nil && ctx.Err() == nil {
			g.Log().Errorf(ctx, "任务中心历史数据清理失败 error=%s", safelog.DiagnosticError(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) cleanupJobData(ctx context.Context, config maintenanceRuntimeConfig, alertMaxAttempts int, now time.Time) error {
	tenantIDs, err := maintenanceTenantIds(ctx)
	if err != nil {
		return err
	}
	return runTenantBatch(ctx, "cleanup", tenantIDs, func(tenantID string) error {
		return s.cleanupTenantJobData(ctx, tenantID, config, alertMaxAttempts, now)
	})
}

func maintenanceTenantIds(ctx context.Context) ([]string, error) {
	var rows []struct {
		Id string `json:"id"`
	}
	if err := pgmodel.Public(ctx, dao.Tenant).Fields("id").Order("id").Scan(&rows); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Id != "" {
			result = append(result, row.Id)
		}
	}
	return result, nil
}

// cleanupTenantJobData 按日志块、告警事件、执行的顺序分批清理一个租户的过期数据，每类各有 cleanupCategoryTimeBudget。
// 清理后不留下指向已删除执行的记录（见 buildDeleteExpiredExecutionsSQL）。
func (s *Service) cleanupTenantJobData(
	ctx context.Context,
	tenantID string,
	config maintenanceRuntimeConfig,
	alertMaxAttempts int,
	now time.Time,
) error {
	var retention jobRetention
	if err := s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
		var err error
		retention, err = jobRetentionForTenantTx(tenantCtx, tx, tenantID)
		return err
	}); err != nil {
		return err
	}
	categories := []struct {
		name string
		sql  string
		args []any
	}{
		{"logs", buildDeleteExpiredLogsSQL(), []any{tenantID, now.AddDate(0, 0, -retention.LogDays), config.BatchSize}},
		{"stale-alerts", buildCancelStaleAlertEventsSQL(), []any{tenantID, now.Add(-staleAlertEventAge), config.BatchSize, alertMaxAttempts, alertReasonStaleCancelled}},
		{"alerts", buildDeleteExpiredAlertEventsSQL(), []any{tenantID, now.AddDate(0, 0, -retention.AlertDays), config.BatchSize, alertMaxAttempts}},
		{"executions", buildDeleteExpiredExecutionsSQL(), []any{tenantID, now.AddDate(0, 0, -retention.executionCleanupDays()), config.BatchSize}},
	}
	for _, category := range categories {
		deleted, drained, err := pgmodel.DeleteInBatchesWithinBudget(ctx, config.BatchSize, cleanupCategoryTimeBudget, func() (int64, error) {
			return s.deleteExpiredBatch(ctx, tenantID, category.sql, category.args...)
		})
		if err != nil {
			return err
		}
		if !drained {
			g.Log().Warningf(ctx, "任务中心历史数据清理用尽时间预算，剩余数据留到下一轮 tenant=%s category=%s deleted=%d",
				tenantID, category.name, deleted)
		}
	}
	return nil
}

// deleteExpiredBatch 在一个独立的租户事务里执行一批清理语句，返回删除的行数。
func (s *Service) deleteExpiredBatch(ctx context.Context, tenantID, statement string, args ...any) (int64, error) {
	var affected int64
	err := s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
		result, err := tx.ExecContext(tenantCtx, statement, args...)
		if err != nil {
			return err
		}
		affected, err = result.RowsAffected()
		return err
	})
	return affected, err
}

func buildDeleteExpiredLogsSQL() string {
	return `
		WITH victims AS (
			SELECT id FROM job_log_chunk
			 WHERE tenant_id=$1 AND created_at<$2
			 ORDER BY created_at,id
			 FOR UPDATE SKIP LOCKED
			 LIMIT $3
		)
		DELETE FROM job_log_chunk target USING victims
		 WHERE target.tenant_id=$1 AND target.id=victims.id
	`
}

// buildCancelStaleAlertEventsSQL 取消创建超过 staleAlertEventAge 仍未发出的告警事件（排队中、失败但还会重试），
// 之后由告警保留期清理一并删除。$5 是取消原因的编码。
func buildCancelStaleAlertEventsSQL() string {
	return `
		WITH victims AS (
			SELECT id FROM job_alert_event
			 WHERE tenant_id=$1 AND created_at<$2 AND deleted_at IS NULL
			   AND (status='queued' OR (status='failed' AND retry_count < $4))
			 ORDER BY created_at,id
			 FOR UPDATE SKIP LOCKED
			 LIMIT $3
		)
		UPDATE job_alert_event target
		   SET status='cancelled',error_message=$5,text_params='{}'::jsonb,updated_at=NOW()
		  FROM victims
		 WHERE target.tenant_id=$1 AND target.id=victims.id
	`
}

func buildDeleteExpiredAlertEventsSQL() string {
	return `
		WITH victims AS (
			SELECT id FROM job_alert_event
			 WHERE tenant_id=$1 AND scheduled_at<$2
			   AND (status='sent' OR status='cancelled' OR (status='failed' AND retry_count >= $4))
			 ORDER BY scheduled_at,id
			 FOR UPDATE SKIP LOCKED
			 LIMIT $3
		)
		DELETE FROM job_alert_event target USING victims
		 WHERE target.tenant_id=$1 AND target.id=victims.id
	`
}

// buildDeleteExpiredExecutionsSQL 删除一批过期的已结束执行，连同它们的分片、尝试和日志。两种执行留到引用它的记录清掉之后：
// 还有未删除告警事件的；还被未删除的子执行（依赖触发的下游执行，parent_execution_id）引用的。子执行在父执行结束后才创建，
// 通常晚于父执行到期，父执行先删会让子执行指向不存在的执行；依赖不能成环，子执行清掉后父执行在下一批或下一轮清理。
func buildDeleteExpiredExecutionsSQL() string {
	return `
		WITH victims AS MATERIALIZED (
			SELECT execution.id FROM job_execution execution
			 WHERE execution.tenant_id=$1 AND execution.status IN ('succeeded','failed','timed_out','cancelled','skipped')
			   AND execution.finished_at<$2
			   AND NOT EXISTS (
				SELECT 1 FROM job_alert_event event
				 WHERE event.tenant_id=execution.tenant_id AND event.execution_id=execution.id
				   AND event.deleted_at IS NULL
			   )
			   AND NOT EXISTS (
				SELECT 1 FROM job_execution child
				 WHERE child.tenant_id=execution.tenant_id AND child.parent_execution_id=execution.id
				   AND child.deleted_at IS NULL
			   )
			 ORDER BY execution.finished_at,execution.id
			 FOR UPDATE SKIP LOCKED
			 LIMIT $3
		), deleted_logs AS (
			DELETE FROM job_log_chunk target USING victims
			 WHERE target.tenant_id=$1 AND target.execution_id=victims.id
		), deleted_attempts AS (
			DELETE FROM job_execution_attempt target USING victims
			 WHERE target.tenant_id=$1 AND target.execution_id=victims.id
		), deleted_shards AS (
			DELETE FROM job_execution_shard target USING victims
			 WHERE target.tenant_id=$1 AND target.execution_id=victims.id
		)
		DELETE FROM job_execution target USING victims
		 WHERE target.tenant_id=$1 AND target.id=victims.id
	`
}
