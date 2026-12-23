package jobcenter

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	jobmodel "vogo/internal/model/jobcenter"
)

// OfflineAgentsTx 返回租户里心跳超时的 Agent 节点，不分类型，失联最久的在前，给「系统监控 → 告警规则」用。
// 有意停下的不算：管理员要求排空的、停用或撤销的、待审核的、所在运行环境已停用或已删除的；从没连上过的也不算。
func (s *Service) OfflineAgentsTx(ctx context.Context, tx gdb.TX, tenantID string, now time.Time) ([]jobmodel.OfflineAgent, error) {
	agents := []jobmodel.OfflineAgent{}
	err := tx.Model(dao.AgentNode.Table()).Ctx(ctx).As("n").Unscoped().
		InnerJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=n.tenant_id AND e.id=n.runtime_environment_id AND e.status='enabled' AND e.deleted_at IS NULL").
		Fields("n.id,COALESCE(NULLIF(n.name,''),n.agent_id) AS name,e.name AS environment_name,n.last_seen_at").
		Where("n.tenant_id", tenantID).Where("n.deleted_at IS NULL").
		WhereIn("n.status", []string{"online", "draining", "offline"}).Where("NOT n.drain_requested").
		Where("n.last_seen_at < ?", s.agentOnlineSince(now)).
		Order("n.last_seen_at ASC,n.id ASC").Scan(&agents)
	return agents, err
}

// QueueWaitsTx 返回租户里在排队的任务，每次执行一条，等待最久的在前。还没到可领取时间的（等着重试）不算排队。
// 一次执行的各个分片能不能被认领是一样的，按执行判断；一个租户没结束的执行最多 maxTenantActiveExecutions 个。
func (s *Service) QueueWaitsTx(ctx context.Context, tx gdb.TX, tenantID string, now time.Time) ([]jobmodel.QueueWait, error) {
	waits := []jobmodel.QueueWait{}
	claimable, args := agentCanClaimCondition(s.agentOnlineSince(now))
	err := tx.Ctx(ctx).Raw(`
		SELECT w.since,r.name AS environment_name,EXISTS (SELECT 1 FROM agent_node n WHERE `+claimable+`) AS has_agent
		  FROM (SELECT execution_id,MIN(available_at) AS since FROM job_execution_attempt
		         WHERE tenant_id=? AND status='queued' AND available_at<=? GROUP BY execution_id) w
		  JOIN job_execution e ON e.tenant_id=? AND e.id=w.execution_id
		  LEFT JOIN agent_runtime_environment r ON r.tenant_id=e.tenant_id AND r.id=e.runtime_environment_id
		 ORDER BY w.since,w.execution_id`, append(args, tenantID, now, tenantID)...).Scan(&waits)
	return waits, err
}
