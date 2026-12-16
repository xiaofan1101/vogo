package agentmanager

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/entity"
)

const (
	defaultDiagnosticRetentionDays = 30
	diagnosticCleanupBatchSize     = 1000
	diagnosticCleanupInterval      = 10 * time.Minute
)

// diagnosticCleanupTimeBudget 是一次维护运行中，单个运行环境分批清理过期诊断数据可用的时间，沿用任务中心清理的同名预算
// （jobcenter cleanupCategoryTimeBudget）。每批是独立的短事务；删满一批就继续下一批，直到删不满（已没有过期数据）、
// 上下文取消或用完预算，剩余数据留到下一轮并记录告警日志。
//
// 产生速度上限：服务端要求同一节点两次受理的诊断上报至少相隔配置间隔的一半（见 diagnosticMinimumGap），
// 配置允许的最短间隔 5 秒时为 2.5 秒，即每个节点每个维护间隔（10 分钟）最多 240 条。保留期只把产生量向后平移，
// 每轮新过期的量与之相同。20 秒预算在每批 1000 行平均耗时 50 毫秒（估算值，未压测）时可删 40 万行，
// 约等于一个环境 1600 个满频节点的产生量；按默认 30 秒间隔则约 1 万个节点。
const diagnosticCleanupTimeBudget = 20 * time.Second

func init() {
	// 诊断清理只用租户事务，不依赖服务实例的状态。
	cleanupcatalog.Register("agent:diagnostics", func(ctx context.Context) error {
		return (&Service{}).cleanupDiagnostics(ctx, time.Now().UTC())
	})
}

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
	if err := pgmodel.Public(ctx, dao.Tenant).Fields("id").Where(tenancy.NotInMaintenanceCondition("tenant.id")).Order("id").Scan(&tenants); err != nil {
		return err
	}
	for _, tenant := range tenants {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.cleanupTenantDiagnostics(ctx, tenant.Id, now); err != nil {
			g.Log().Errorf(ctx, "Agent 诊断租户数据清理失败 tenant=%s error=%s", safeLogValue(tenant.Id), agentManagerLogDetail(err))
		}
	}
	return nil
}

// cleanupTenantDiagnostics 按每个配置的保留天数，分批清理该运行环境的过期诊断数据，每个环境各有 diagnosticCleanupTimeBudget。
func (s *Service) cleanupTenantDiagnostics(ctx context.Context, tenantID string, now time.Time) error {
	var configurations []entity.AgentConfiguration
	if err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		return tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Fields("runtime_environment_id,settings").Where("tenant_id", tenantID).
			Scan(&configurations)
	}); err != nil {
		return err
	}
	for _, configuration := range configurations {
		environmentID := configuration.RuntimeEnvironmentId
		cutoff := now.AddDate(0, 0, -diagnosticRetentionDays(configuration.Settings))
		deleted, drained, err := pgmodel.DeleteInBatchesWithinBudget(ctx, diagnosticCleanupBatchSize, diagnosticCleanupTimeBudget, func() (int64, error) {
			return s.deleteExpiredDiagnosticBatch(ctx, tenantID, environmentID, cutoff)
		})
		if err != nil {
			return err
		}
		if !drained {
			g.Log().Warningf(ctx, "Agent 诊断历史数据清理用尽时间预算，剩余数据留到下一轮 tenant=%s environment=%d deleted=%d",
				safeLogValue(tenantID), environmentID, deleted)
		}
	}
	return nil
}

// deleteExpiredDiagnosticBatch 在一个独立的租户事务里删除一批过期诊断数据，返回删除的行数。
func (s *Service) deleteExpiredDiagnosticBatch(ctx context.Context, tenantID string, environmentID int64, cutoff time.Time) (int64, error) {
	var affected int64
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		result, err := tx.ExecContext(txCtx, buildDeleteExpiredDiagnosticsSQL(), tenantID, environmentID, cutoff, diagnosticCleanupBatchSize)
		if err != nil {
			return err
		}
		affected, err = result.RowsAffected()
		return err
	})
	return affected, err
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
