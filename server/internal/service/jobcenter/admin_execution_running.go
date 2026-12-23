package jobcenter

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/pgmodel"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
)

// NodeRunningExecutions 返回分给一个 Task Agent 节点、还没有结束的任务，分页，先开始的在前。
// 只列当前用户数据范围内的，范围外的只计数，不给任务名称。
// 别的 Agent 类型不执行任务中心的任务，它们的运行中任务由各自的模块提供，这里报错。
func (s *Service) NodeRunningExecutions(ctx context.Context, input jobmodel.NodeRunningInput) (*jobmodel.NodeRunningOutput, error) {
	tenantID := tenantIdFromContext(ctx)
	var node entity.AgentNode
	if err := optionalScanError(dao.AgentNode.Ctx(ctx).Fields("id,agent_type").
		Where(do.AgentNode{Id: input.NodeId, TenantId: tenantID}).Scan(&node)); err != nil {
		return nil, err
	}
	if node.Id == 0 {
		return nil, inputError("agent.node_not_found")
	}
	if node.AgentType != agentmodel.AgentTypeTask {
		return nil, inputError("job.node_not_task_agent")
	}
	all := func() *gdb.Model {
		return dao.JobExecutionAttempt.Ctx(ctx).As("a").
			InnerJoin(dao.JobExecution.Table()+" e", "e.tenant_id=a.tenant_id AND e.id=a.execution_id").
			Where("a.tenant_id", tenantID).Where("a.agent_id", input.NodeId).
			WhereIn("a.status", []string{jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling})
	}
	count, err := all().Count()
	if err != nil {
		return nil, err
	}
	output := &jobmodel.NodeRunningOutput{Items: []jobmodel.NodeRunningItem{}}
	visible, err := applyExecutionSnapshotDataScope(ctx, all(), "e")
	if err != nil {
		return nil, err
	}
	permitted, err := visible.Clone().Count()
	if err != nil {
		return nil, err
	}
	output.Hidden = max(count-permitted, 0)
	if input.Status != "" {
		visible = visible.Where("a.status", input.Status)
	}
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		// 输入的是数字时另外按执行 ID 精确匹配。
		executionID, _ := strconv.ParseInt(keyword, 10, 64)
		visible = visible.Where("("+fieldpolicy.KeywordSQL(ctx, "e.job_name ILIKE ?")+" OR e.id = ?)", pgmodel.LikeContains(keyword), executionID)
	}
	if output.Total, err = visible.Clone().Count(); err != nil {
		return nil, err
	}
	err = visible.LeftJoin(dao.JobExecutionShard.Table()+" s", "s.tenant_id=a.tenant_id AND s.id=a.shard_id").
		Fields(`a.id,a.execution_id,e.job_name,e.definition_snapshot->>'handlerType' AS handler_type,s.shard_index,a.status,
			COALESCE(a.started_at,a.dispatched_at) AS started_at,
			COALESCE(EXTRACT(EPOCH FROM (NOW()-COALESCE(a.started_at,a.dispatched_at)))*1000,0)::bigint AS duration_ms`).
		Order("COALESCE(a.started_at,a.dispatched_at) ASC,a.id ASC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&output.Items)
	return output, err
}
