package job

import (
	"context"

	"vogo/api/admin/jobcenter/job/v1"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.jobCenterSvc.JobUpdate(ctx, jobmodel.JobUpdateInput{Id: req.Id, JobCreateInput: jobmodel.JobCreateInput{EnvironmentId: req.EnvironmentId, AgentSelector: req.AgentSelector, DeptId: req.DeptId, Code: req.Code, Name: req.Name, Description: req.Description, ScheduleType: req.TriggerType, CronExpression: req.CronExpression, Timezone: req.Timezone, IntervalSeconds: req.IntervalSeconds, MisfirePolicy: req.MisfirePolicy, HandlerType: req.HandlerType, HandlerParams: req.HandlerParams, SecretParams: toModelSecretParams(req.SecretParams), RouteStrategy: req.RouteStrategy, BlockStrategy: req.BlockStrategy, TimeoutSeconds: req.TimeoutSeconds, RetryCount: req.RetryCount, RetryIntervalSeconds: req.RetryIntervalSeconds, ShardCount: req.ShardCount, MaxConcurrency: req.MaxConcurrency, Dependencies: toModelDependencies(req.Dependencies), ApiTriggerEnabled: req.ApiTriggerEnabled, Enabled: req.Enabled}})
	return &v1.UpdateRes{Id: id}, err
}
