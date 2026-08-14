package jobcenter

import (
	"context"

	"vogo/internal/dao"
	jobmodel "vogo/internal/model/jobcenter"
)

func (s *Service) Overview(ctx context.Context) (*jobmodel.OverviewOutput, error) {
	tenantID := tenantIdFromContext(ctx)
	var output jobmodel.OverviewOutput
	jobQuery := dao.JobDefinition.Ctx(ctx).As("j").Where("j.tenant_id", tenantID).Where("j.deleted_at IS NULL")
	var err error
	jobQuery, err = applyJobDataScope(ctx, jobQuery, "j")
	if err != nil {
		return nil, err
	}
	if output.JobCount, err = jobQuery.Clone().Count(); err != nil {
		return nil, err
	}
	if output.EnabledJobCount, err = jobQuery.Clone().Where("j.status", jobmodel.StatusEnabled).Count(); err != nil {
		return nil, err
	}
	var environmentIDs []int64
	if err = jobQuery.Clone().Fields("DISTINCT j.runtime_environment_id").Scan(&environmentIDs); err != nil {
		return nil, err
	}
	if len(environmentIDs) > 0 {
		nodes := dao.AgentNode.Ctx(ctx).Where("tenant_id", tenantID).WhereIn("runtime_environment_id", environmentIDs).Where("deleted_at IS NULL")
		if output.AgentCount, err = nodes.Clone().Count(); err != nil {
			return nil, err
		}
		if output.OnlineAgentCount, err = nodes.Clone().Where("status", "online").Count(); err != nil {
			return nil, err
		}
	}
	executions := dao.JobExecution.Ctx(ctx).As("e").Where("e.tenant_id", tenantID).Where("e.deleted_at IS NULL")
	executions, err = applyExecutionSnapshotDataScope(ctx, executions, "e")
	if err != nil {
		return nil, err
	}
	if output.RunningExecutionCount, err = executions.Clone().WhereIn("e.status", []string{"dispatching", "running", "cancelling"}).Count(); err != nil {
		return nil, err
	}
	today := executions.Clone().Where("e.created_at >= CURRENT_DATE")
	if output.TodayExecutionCount, err = today.Clone().Count(); err != nil {
		return nil, err
	}
	if output.TodaySuccessCount, err = today.Clone().Where("e.status", jobmodel.ExecutionStatusSucceeded).Count(); err != nil {
		return nil, err
	}
	if output.TodayFailedCount, err = today.Clone().WhereIn("e.status", []string{jobmodel.ExecutionStatusFailed, jobmodel.ExecutionStatusTimedOut}).Count(); err != nil {
		return nil, err
	}
	return &output, nil
}
