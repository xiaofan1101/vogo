package overview

import (
	"context"

	"vogo/api/admin/jobcenter/overview/v1"
)

func (c *ControllerV1) Overview(ctx context.Context, _ *v1.OverviewReq) (*v1.OverviewRes, error) {
	data, err := c.jobCenterSvc.Overview(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.OverviewRes{
		JobCount: data.JobCount, EnabledJobCount: data.EnabledJobCount,
		AgentCount: data.AgentCount, OnlineAgentCount: data.OnlineAgentCount,
		RunningExecutionCount: data.RunningExecutionCount, TodayExecutionCount: data.TodayExecutionCount,
		TodaySuccessCount: data.TodaySuccessCount, TodayFailedCount: data.TodayFailedCount,
	}, nil
}
