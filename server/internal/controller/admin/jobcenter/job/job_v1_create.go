package job

import (
	"context"

	"vogo/api/admin/jobcenter/job/v1"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.jobCenterSvc.JobCreate(ctx, jobmodel.JobCreateInput{EnvironmentId: req.EnvironmentId, AgentSelector: req.AgentSelector, DeptId: req.DeptId, Code: req.Code,
		Name: req.Name, Description: req.Description, ScheduleType: req.TriggerType, CronExpression: req.CronExpression, Timezone: req.Timezone,
		IntervalSeconds: req.IntervalSeconds, MisfirePolicy: req.MisfirePolicy, HandlerType: req.HandlerType,
		HandlerParams: req.HandlerParams, SecretParams: toModelSecretParams(req.SecretParams), RouteStrategy: req.RouteStrategy, BlockStrategy: req.BlockStrategy, TimeoutSeconds: req.TimeoutSeconds,
		RetryCount: req.RetryCount, RetryIntervalSeconds: req.RetryIntervalSeconds, ShardCount: req.ShardCount, MaxConcurrency: req.MaxConcurrency,
		Dependencies: toModelDependencies(req.Dependencies), ApiTriggerEnabled: req.ApiTriggerEnabled, Enabled: req.Enabled})
	return &v1.CreateRes{Id: id}, err
}
