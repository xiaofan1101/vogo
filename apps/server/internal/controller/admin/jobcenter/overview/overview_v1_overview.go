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
	trend := make([]v1.ExecutionBucket, 0, len(data.Trend))
	for _, bucket := range data.Trend {
		trend = append(trend, v1.ExecutionBucket(bucket))
	}
	ranking := make([]v1.FailureRank, 0, len(data.FailureRanking))
	for _, rank := range data.FailureRanking {
		ranking = append(ranking, v1.FailureRank(rank))
	}
	return &v1.OverviewRes{
		TodayFrom: data.TodayFrom, TodayTo: data.TodayTo, QueuedExecutionCount: data.QueuedExecutionCount, TodayTimedOutCount: data.TodayTimedOutCount,
		Trend: trend, FailureRanking: ranking,
		JobCount: data.JobCount, EnabledJobCount: data.EnabledJobCount,
		AgentCount: data.AgentCount, OnlineAgentCount: data.OnlineAgentCount,
		RunningExecutionCount: data.RunningExecutionCount, TodayExecutionCount: data.TodayExecutionCount,
		TodaySuccessCount: data.TodaySuccessCount, TodayFailedCount: data.TodayFailedCount,
	}, nil
}
