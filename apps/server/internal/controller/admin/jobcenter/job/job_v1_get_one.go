package job

import (
	"context"

	"vogo/api/admin/jobcenter/job/v1"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	data, err := c.jobCenterSvc.JobDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetOneRes{Id: data.Id, EnvironmentId: data.EnvironmentId, AgentSelector: data.AgentSelector, DeptId: data.DeptId, Code: data.Code, Name: data.Name,
		Description: data.Description, TriggerType: data.ScheduleType, CronExpression: data.CronExpression, Timezone: data.Timezone,
		IntervalSeconds: data.IntervalSeconds, MisfirePolicy: data.MisfirePolicy, HandlerType: data.HandlerType,
		HandlerParams: data.HandlerParams, SecretParams: data.SavedSecretParams, RouteStrategy: data.RouteStrategy, BlockStrategy: data.BlockStrategy, TimeoutSeconds: data.TimeoutSeconds,
		RetryCount: data.RetryCount, RetryIntervalSeconds: data.RetryIntervalSeconds, ShardCount: data.ShardCount, MaxConcurrency: data.MaxConcurrency,
		Dependencies: toAPIDependencies(data.Dependencies), ApiTriggerEnabled: data.ApiTriggerEnabled, Status: data.Status, CreatedAt: data.CreatedAt, UpdatedAt: data.UpdatedAt}, nil
}
