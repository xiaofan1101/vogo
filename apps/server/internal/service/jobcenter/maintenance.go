package jobcenter

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/security/safelog"
)

type maintenanceRuntimeConfig struct {
	Interval               time.Duration
	BatchSize              int
	LogRetentionDays       int
	ExecutionRetentionDays int
	AlertRetentionDays     int
}

func defaultMaintenanceRuntimeConfig() maintenanceRuntimeConfig {
	return maintenanceRuntimeConfig{
		Interval: 10 * time.Minute, BatchSize: 1000,
		LogRetentionDays: 30, ExecutionRetentionDays: 90, AlertRetentionDays: 90,
	}
}

func loadMaintenanceRuntimeConfig(ctx context.Context) (maintenanceRuntimeConfig, error) {
	defaults := defaultMaintenanceRuntimeConfig()
	read := func(key string, fallback int) int {
		value, _ := g.Cfg().Get(ctx, "jobCenter.cleanup."+key, fallback)
		return value.Int()
	}
	config := maintenanceRuntimeConfig{
		Interval:               time.Duration(read("intervalMinutes", int(defaults.Interval/time.Minute))) * time.Minute,
		BatchSize:              read("batchSize", defaults.BatchSize),
		LogRetentionDays:       read("logRetentionDays", defaults.LogRetentionDays),
		ExecutionRetentionDays: read("executionRetentionDays", defaults.ExecutionRetentionDays),
		AlertRetentionDays:     read("alertRetentionDays", defaults.AlertRetentionDays),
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
	for name, days := range map[string]int{
		"logRetentionDays": config.LogRetentionDays, "executionRetentionDays": config.ExecutionRetentionDays,
		"alertRetentionDays": config.AlertRetentionDays,
	} {
		if days < 1 || days > 3650 {
			return gerror.Newf("jobCenter.cleanup.%s 必须在 1 到 3650 之间", name)
		}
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
	logCutoff := now.AddDate(0, 0, -config.LogRetentionDays)
	if _, err := tx.ExecContext(ctx, buildDeleteExpiredLogsSQL(), tenantID, logCutoff, config.BatchSize); err != nil {
		return err
	}
	alertCutoff := now.AddDate(0, 0, -config.AlertRetentionDays)
	if _, err := tx.ExecContext(ctx, buildDeleteExpiredAlertEventsSQL(), tenantID, alertCutoff, config.BatchSize, alertMaxAttempts); err != nil {
		return err
	}
	executionCutoff := now.AddDate(0, 0, -config.ExecutionRetentionDays)
	_, err := tx.ExecContext(ctx, buildDeleteExpiredExecutionsSQL(), tenantID, executionCutoff, config.BatchSize)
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
