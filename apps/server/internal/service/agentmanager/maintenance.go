package agentmanager

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/model/entity"
)

const (
	defaultDiagnosticRetentionDays = 30
	diagnosticCleanupBatchSize     = 1000
	diagnosticCleanupInterval      = 10 * time.Minute
)

func (s *Service) diagnosticMaintenanceLoop(ctx context.Context) {
	ticker := time.NewTicker(diagnosticCleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.cleanupDiagnostics(ctx, time.Now().UTC()); err != nil && ctx.Err() == nil {
				g.Log().Errorf(ctx, "Agent 诊断历史数据清理失败 error=%s", agentManagerLogDetail(err))
			}
		}
	}
}

func (s *Service) cleanupDiagnostics(ctx context.Context, now time.Time) error {
	var tenants []struct {
		Id string `json:"id"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		"SELECT id FROM public.tenant WHERE deleted_at IS NULL ORDER BY id",
	).Scan(&tenants); err != nil {
		return err
	}
	for _, tenant := range tenants {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.withTenant(ctx, tenant.Id, func(txCtx context.Context, tx gdb.TX) error {
			var configurations []entity.AgentConfiguration
			if err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
				Fields("runtime_environment_id,settings").Where("tenant_id", tenant.Id).
				Where("deleted_at IS NULL").Scan(&configurations); err != nil {
				return err
			}
			for _, configuration := range configurations {
				cutoff := now.AddDate(0, 0, -diagnosticRetentionDays(configuration.Settings))
				if _, err := tx.ExecContext(txCtx, buildDeleteExpiredDiagnosticsSQL(), tenant.Id,
					configuration.RuntimeEnvironmentId, cutoff, diagnosticCleanupBatchSize); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			g.Log().Errorf(ctx, "Agent 诊断租户数据清理失败 tenant=%s error=%s", safeLogValue(tenant.Id), agentManagerLogDetail(err))
		}
	}
	return nil
}

func diagnosticRetentionDays(settings *gjson.Json) int {
	if settings == nil {
		return defaultDiagnosticRetentionDays
	}
	days := settings.Get("diagnosticRetentionDays").Int()
	if days < 1 || days > 365 {
		return defaultDiagnosticRetentionDays
	}
	return days
}

func buildDeleteExpiredDiagnosticsSQL() string {
	return `
		WITH victims AS (
			SELECT id FROM agent_diagnostic_sample
			 WHERE tenant_id=$1 AND runtime_environment_id=$2 AND collected_at<$3
			 ORDER BY collected_at,id
			 FOR UPDATE SKIP LOCKED
			 LIMIT $4
		)
		DELETE FROM agent_diagnostic_sample target USING victims
		 WHERE target.tenant_id=$1 AND target.id=victims.id
	`
}
