package jobcenter

import (
	"context"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/security/safelog"
	systemconfig "vogo/internal/service/system/config"
)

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
		return s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
			return cleanupTenantJobData(tenantCtx, tx, tenantID, config, alertMaxAttempts, now)
		})
	})
}

func maintenanceTenantIds(ctx context.Context) ([]string, error) {
	var rows []struct {
		Id string `json:"id"`
	}
	if err := dbmodel.Public(ctx, dao.Tenant).Fields("id").Order("id").Scan(&rows); err != nil {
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

func cleanupTenantJobData(
	ctx context.Context,
	tx gdb.TX,
	tenantID string,
	config maintenanceRuntimeConfig,
	alertMaxAttempts int,
	now time.Time,
) error {
	retention, err := jobRetentionForTenantTx(ctx, tx, tenantID)
	if err != nil {
		return err
	}
	logCutoff := now.AddDate(0, 0, -retention.LogDays)
	if _, err := tx.ExecContext(ctx, buildDeleteExpiredLogsSQL(), tenantID, logCutoff, config.BatchSize); err != nil {
		return err
	}
	alertCutoff := now.AddDate(0, 0, -retention.AlertDays)
	if _, err := tx.ExecContext(ctx, buildDeleteExpiredAlertEventsSQL(), tenantID, alertCutoff, config.BatchSize, alertMaxAttempts); err != nil {
		return err
	}
	executionCutoff := now.AddDate(0, 0, -retention.ExecutionDays)
	_, err = tx.ExecContext(ctx, buildDeleteExpiredExecutionsSQL(), tenantID, executionCutoff, config.BatchSize)
	return err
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
