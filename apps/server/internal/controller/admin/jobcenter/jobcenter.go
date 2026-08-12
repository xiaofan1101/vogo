package jobcenter

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/jobcenter"
	"vogo/internal/consts"
	jobmodel "vogo/internal/model/jobcenter"
	jobcenterService "vogo/internal/service/jobcenter"
)

var JobCenter = cJobCenter{}

type cJobCenter struct{}

func (c *cJobCenter) Overview(ctx context.Context, _ *v1.OverviewReq) (*v1.OverviewRes, error) {
	data, err := jobcenterService.JobCenter().Overview(ctx)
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

func (c *cJobCenter) ExecutorGroupList(ctx context.Context, req *v1.ExecutorGroupListReq) (*v1.ExecutorGroupListRes, error) {
	data, err := jobcenterService.JobCenter().ExecutorGroupList(ctx, jobmodel.ExecutorGroupListInput{
		PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.ExecutorGroupItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.ExecutorGroupItem{Id: item.Id, Code: item.Code, Name: item.Name, Description: item.Description,
			Status: item.Status, RouteStrategy: item.RouteStrategy, BlockStrategy: item.BlockStrategy, MaxConcurrency: item.MaxConcurrency,
			TrustedExecution: item.TrustedExecution, AgentCount: item.AgentCount, OnlineAgentCount: item.OnlineAgentCount, UpdatedAt: item.UpdatedAt})
	}
	return &v1.ExecutorGroupListRes{Items: items, Total: data.Total}, nil
}

func (c *cJobCenter) ExecutorGroupOptions(ctx context.Context, _ *v1.ExecutorGroupOptionsReq) (*v1.ExecutorGroupOptionsRes, error) {
	data, err := jobcenterService.JobCenter().ExecutorGroupOptions(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.ExecutorGroupOption, 0, len(data))
	for _, item := range data {
		items = append(items, v1.ExecutorGroupOption{
			Id: item.Id, Code: item.Code, Name: item.Name, TrustedExecution: item.TrustedExecution,
		})
	}
	return &v1.ExecutorGroupOptionsRes{Items: items}, nil
}

func (c *cJobCenter) ExecutorGroupSave(ctx context.Context, req *v1.ExecutorGroupSaveReq) (*v1.ExecutorGroupSaveRes, error) {
	id, err := jobcenterService.JobCenter().ExecutorGroupSave(ctx, jobmodel.ExecutorGroupSaveInput{
		Id: req.Id, Code: req.Code, Name: req.Name, Description: req.Description, RouteStrategy: req.RouteStrategy,
		BlockStrategy: req.BlockStrategy, MaxConcurrency: req.MaxConcurrency, TrustedExecution: req.TrustedExecution, Enabled: req.Enabled,
	})
	return &v1.ExecutorGroupSaveRes{Id: id}, err
}

func (c *cJobCenter) ExecutorGroupDelete(ctx context.Context, req *v1.ExecutorGroupDeleteReq) (*v1.ExecutorGroupDeleteRes, error) {
	err := jobcenterService.JobCenter().ExecutorGroupDelete(ctx, req.Id)
	return &v1.ExecutorGroupDeleteRes{}, err
}

func (c *cJobCenter) ExecutorGroupStatus(ctx context.Context, req *v1.ExecutorGroupStatusReq) (*v1.ExecutorGroupStatusRes, error) {
	err := jobcenterService.JobCenter().ExecutorGroupStatus(ctx, req.Id, req.Enabled)
	return &v1.ExecutorGroupStatusRes{}, err
}

func (c *cJobCenter) AgentList(ctx context.Context, req *v1.AgentListReq) (*v1.AgentListRes, error) {
	data, err := jobcenterService.JobCenter().AgentList(ctx, jobmodel.AgentListInput{
		PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, GroupId: req.GroupId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.AgentItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.AgentItem{Id: item.Id, GroupId: item.GroupId, GroupName: item.GroupName, AgentId: item.AgentId,
			Name: item.Name, Hostname: item.Hostname, Ip: item.Ip, Version: item.Version, Os: item.Os, Arch: item.Arch,
			Status: item.Status, TotalSlots: item.TotalSlots, AvailableSlots: item.AvailableSlots, LastSeenAt: item.LastSeenAt, UpdatedAt: item.UpdatedAt})
	}
	return &v1.AgentListRes{Items: items, Total: data.Total}, nil
}

func (c *cJobCenter) AgentCredential(ctx context.Context, req *v1.AgentCredentialReq) (*v1.AgentCredentialRes, error) {
	data, err := jobcenterService.JobCenter().AgentCredential(ctx, jobmodel.AgentCredentialInput{Id: req.Id, GroupId: req.GroupId, AgentId: req.AgentId, Name: req.Name})
	if err != nil {
		return nil, err
	}
	return &v1.AgentCredentialRes{Id: data.Id, TokenId: data.TokenId, Token: data.Token, ExpiresAt: data.ExpiresAt}, nil
}

func (c *cJobCenter) AgentStatus(ctx context.Context, req *v1.AgentStatusReq) (*v1.AgentStatusRes, error) {
	err := jobcenterService.JobCenter().AgentStatus(ctx, jobmodel.AgentStatusInput{Id: req.Id, Enabled: req.Enabled})
	return &v1.AgentStatusRes{}, err
}

func (c *cJobCenter) AgentDrain(ctx context.Context, req *v1.AgentDrainReq) (*v1.AgentDrainRes, error) {
	err := jobcenterService.JobCenter().AgentDrain(ctx, jobmodel.AgentDrainInput{Id: req.Id, Draining: req.Draining})
	return &v1.AgentDrainRes{}, err
}

func (c *cJobCenter) AgentDelete(ctx context.Context, req *v1.AgentDeleteReq) (*v1.AgentDeleteRes, error) {
	err := jobcenterService.JobCenter().AgentDelete(ctx, req.Id)
	return &v1.AgentDeleteRes{}, err
}

func (c *cJobCenter) JobList(ctx context.Context, req *v1.JobListReq) (*v1.JobListRes, error) {
	data, err := jobcenterService.JobCenter().JobList(ctx, jobmodel.JobListInput{
		PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, GroupId: req.GroupId,
		Status: req.Status, ScheduleType: req.TriggerType,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.JobItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.JobItem{Id: item.Id, GroupId: item.GroupId, GroupName: item.GroupName, Code: item.Code, Name: item.Name,
			TriggerType: item.ScheduleType, CronExpression: item.CronExpression, Timezone: item.Timezone, IntervalSeconds: item.IntervalSeconds,
			HandlerType: item.HandlerType, HandlerName: item.HandlerName, RouteStrategy: item.RouteStrategy, BlockStrategy: item.BlockStrategy,
			ApiTriggerEnabled: item.ApiTriggerEnabled, Status: item.Status, NextTriggerAt: item.NextTriggerAt, LastTriggeredAt: item.LastTriggeredAt, UpdatedAt: item.UpdatedAt})
	}
	return &v1.JobListRes{Items: items, Total: data.Total}, nil
}

func (c *cJobCenter) JobOptions(ctx context.Context, _ *v1.JobOptionsReq) (*v1.JobOptionsRes, error) {
	data, err := jobcenterService.JobCenter().JobOptions(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.JobOption, 0, len(data))
	for _, item := range data {
		items = append(items, v1.JobOption{Id: item.Id, Code: item.Code, Name: item.Name})
	}
	return &v1.JobOptionsRes{Items: items}, nil
}

func (c *cJobCenter) JobDetail(ctx context.Context, req *v1.JobDetailReq) (*v1.JobDetailRes, error) {
	data, err := jobcenterService.JobCenter().JobDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.JobDetailRes{Id: data.Id, GroupId: data.GroupId, DeptId: data.DeptId, Code: data.Code, Name: data.Name,
		Description: data.Description, TriggerType: data.ScheduleType, CronExpression: data.CronExpression, Timezone: data.Timezone,
		IntervalSeconds: data.IntervalSeconds, MisfirePolicy: data.MisfirePolicy, HandlerType: data.HandlerType, HandlerName: data.HandlerName,
		HandlerParams: data.HandlerParams, RouteStrategy: data.RouteStrategy, BlockStrategy: data.BlockStrategy, TimeoutSeconds: data.TimeoutSeconds,
		RetryCount: data.RetryCount, RetryIntervalSeconds: data.RetryIntervalSeconds, ShardCount: data.ShardCount, MaxConcurrency: data.MaxConcurrency,
		Dependencies: toAPIDependencies(data.Dependencies), ApiTriggerEnabled: data.ApiTriggerEnabled, Status: data.Status, CreatedAt: data.CreatedAt, UpdatedAt: data.UpdatedAt}, nil
}

func (c *cJobCenter) JobSave(ctx context.Context, req *v1.JobSaveReq) (*v1.JobSaveRes, error) {
	id, err := jobcenterService.JobCenter().JobSave(ctx, jobmodel.JobSaveInput{Id: req.Id, GroupId: req.GroupId, DeptId: req.DeptId, Code: req.Code,
		Name: req.Name, Description: req.Description, ScheduleType: req.TriggerType, CronExpression: req.CronExpression, Timezone: req.Timezone,
		IntervalSeconds: req.IntervalSeconds, MisfirePolicy: req.MisfirePolicy, HandlerType: req.HandlerType, HandlerName: req.HandlerName,
		HandlerParams: req.HandlerParams, RouteStrategy: req.RouteStrategy, BlockStrategy: req.BlockStrategy, TimeoutSeconds: req.TimeoutSeconds,
		RetryCount: req.RetryCount, RetryIntervalSeconds: req.RetryIntervalSeconds, ShardCount: req.ShardCount, MaxConcurrency: req.MaxConcurrency,
		Dependencies: toModelDependencies(req.Dependencies), ApiTriggerEnabled: req.ApiTriggerEnabled, Enabled: req.Enabled})
	return &v1.JobSaveRes{Id: id}, err
}

func (c *cJobCenter) JobDelete(ctx context.Context, req *v1.JobDeleteReq) (*v1.JobDeleteRes, error) {
	err := jobcenterService.JobCenter().JobDelete(ctx, req.Id)
	return &v1.JobDeleteRes{}, err
}

func (c *cJobCenter) JobStatus(ctx context.Context, req *v1.JobStatusReq) (*v1.JobStatusRes, error) {
	err := jobcenterService.JobCenter().JobStatus(ctx, req.Id, req.Enabled)
	return &v1.JobStatusRes{}, err
}

func (c *cJobCenter) JobTrigger(ctx context.Context, req *v1.JobTriggerReq) (*v1.JobTriggerRes, error) {
	data, err := jobcenterService.JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: req.Id, RequestId: req.RequestId, Params: req.Params, Source: "manual", OperatorId: currentUserID(ctx)})
	if err != nil {
		return nil, err
	}
	return &v1.JobTriggerRes{ExecutionId: data.ExecutionId}, nil
}

func (c *cJobCenter) JobAPICredential(ctx context.Context, req *v1.JobAPICredentialReq) (*v1.JobAPICredentialRes, error) {
	data, err := jobcenterService.JobCenter().JobAPICredential(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.JobAPICredentialRes{TokenId: data.TokenId, Token: data.Token, CreatedAt: data.CreatedAt}, nil
}

func (c *cJobCenter) ExecutionList(ctx context.Context, req *v1.ExecutionListReq) (*v1.ExecutionListRes, error) {
	data, err := jobcenterService.JobCenter().ExecutionList(ctx, jobmodel.ExecutionListInput{PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		JobId: req.JobId, Status: req.Status, TriggerType: req.TriggerType, StartedFrom: req.StartedFrom, StartedTo: req.StartedTo})
	if err != nil {
		return nil, err
	}
	items := make([]v1.ExecutionItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, toAPIExecutionItem(item))
	}
	return &v1.ExecutionListRes{Items: items, Total: data.Total}, nil
}

func (c *cJobCenter) ExecutionDetail(ctx context.Context, req *v1.ExecutionDetailReq) (*v1.ExecutionDetailRes, error) {
	data, err := jobcenterService.JobCenter().ExecutionDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	triggerParams, err := decodeJSONMap(data.TriggerParams)
	if err != nil {
		return nil, err
	}
	result, err := decodeJSONMap(data.Result)
	if err != nil {
		return nil, err
	}
	shards := make([]v1.ExecutionShardItem, 0, len(data.Shards))
	for _, item := range data.Shards {
		shards = append(shards, v1.ExecutionShardItem{Id: item.Id, ExecutionId: item.ExecutionId, ShardIndex: item.ShardIndex, ShardTotal: item.ShardTotal,
			Status: item.Status, CurrentAttempt: item.CurrentAttempt, AgentId: item.AgentId, AgentName: item.AgentName, StartedAt: item.StartedAt, FinishedAt: item.FinishedAt, Error: item.Error})
	}
	attempts := make([]v1.ExecutionAttemptItem, 0, len(data.Attempts))
	for _, item := range data.Attempts {
		attempts = append(attempts, v1.ExecutionAttemptItem{Id: item.Id, ExecutionId: item.ExecutionId, ShardId: item.ShardId, AgentId: item.AgentId,
			AttemptNo: item.AttemptNo, Status: item.Status, DispatchedAt: item.DispatchedAt, StartedAt: item.StartedAt, FinishedAt: item.FinishedAt, DurationMs: item.DurationMs, Error: item.Error})
	}
	return &v1.ExecutionDetailRes{ExecutionItem: toAPIExecutionItem(data.ExecutionItem), TriggerParams: triggerParams, Result: result, Shards: shards, Attempts: attempts}, nil
}

func (c *cJobCenter) ExecutionCancel(ctx context.Context, req *v1.ExecutionCancelReq) (*v1.ExecutionCancelRes, error) {
	err := jobcenterService.JobCenter().ExecutionCancel(ctx, jobmodel.ExecutionActionInput{Id: req.Id, Reason: req.Reason, OperatorId: currentUserID(ctx)})
	return &v1.ExecutionCancelRes{}, err
}

func (c *cJobCenter) ExecutionRetry(ctx context.Context, req *v1.ExecutionRetryReq) (*v1.ExecutionRetryRes, error) {
	data, err := jobcenterService.JobCenter().ExecutionRetry(ctx, jobmodel.ExecutionActionInput{Id: req.Id, Reason: req.Reason, OperatorId: currentUserID(ctx)})
	if err != nil {
		return nil, err
	}
	return &v1.ExecutionRetryRes{ExecutionId: data.ExecutionId}, nil
}

func (c *cJobCenter) ExecutionLogs(ctx context.Context, req *v1.ExecutionLogsReq) (*v1.ExecutionLogsRes, error) {
	data, err := jobcenterService.JobCenter().ExecutionLogs(ctx, jobmodel.ExecutionLogsInput{ExecutionId: req.ExecutionId, Cursor: req.Cursor, Limit: req.Limit})
	if err != nil {
		return nil, err
	}
	items := make([]v1.ExecutionLogItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.ExecutionLogItem{Seq: item.Seq, ShardIndex: item.ShardIndex, AttemptNo: item.AttemptNo, Stream: item.Stream, Level: item.Level, Content: item.Content, LoggedAt: item.LoggedAt})
	}
	return &v1.ExecutionLogsRes{Items: items, NextCursor: data.NextCursor, HasMore: data.HasMore, Terminal: data.Terminal}, nil
}

func (c *cJobCenter) AlertRuleList(ctx context.Context, req *v1.AlertRuleListReq) (*v1.AlertRuleListRes, error) {
	data, err := jobcenterService.JobCenter().AlertRuleList(ctx, jobmodel.AlertRuleListInput{PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, JobId: req.JobId, Status: req.Status})
	if err != nil {
		return nil, err
	}
	items := make([]v1.AlertRuleItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.AlertRuleItem{Id: item.Id, Name: item.Name, JobId: item.JobId, JobName: item.JobName, EventTypes: item.EventTypes,
			Channels: item.Channels, Receivers: item.Receivers, CooldownSeconds: item.CooldownSeconds, Status: item.Status, UpdatedAt: item.UpdatedAt})
	}
	return &v1.AlertRuleListRes{Items: items, Total: data.Total}, nil
}

func (c *cJobCenter) AlertRuleSave(ctx context.Context, req *v1.AlertRuleSaveReq) (*v1.AlertRuleSaveRes, error) {
	id, err := jobcenterService.JobCenter().AlertRuleSave(ctx, jobmodel.AlertRuleSaveInput{Id: req.Id, Name: req.Name, JobId: req.JobId,
		EventTypes: req.EventTypes, Channels: req.Channels, Receivers: req.Receivers, CooldownSeconds: req.CooldownSeconds, Enabled: req.Enabled})
	return &v1.AlertRuleSaveRes{Id: id}, err
}

func (c *cJobCenter) AlertRuleDelete(ctx context.Context, req *v1.AlertRuleDeleteReq) (*v1.AlertRuleDeleteRes, error) {
	err := jobcenterService.JobCenter().AlertRuleDelete(ctx, req.Id)
	return &v1.AlertRuleDeleteRes{}, err
}

func (c *cJobCenter) AlertRuleStatus(ctx context.Context, req *v1.AlertRuleStatusReq) (*v1.AlertRuleStatusRes, error) {
	err := jobcenterService.JobCenter().AlertRuleStatus(ctx, req.Id, req.Enabled)
	return &v1.AlertRuleStatusRes{}, err
}

func (c *cJobCenter) AlertEventList(ctx context.Context, req *v1.AlertEventListReq) (*v1.AlertEventListRes, error) {
	data, err := jobcenterService.JobCenter().AlertEventList(ctx, jobmodel.AlertEventListInput{
		PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, RuleId: req.RuleId, JobId: req.JobId,
		ExecutionId: req.ExecutionId, Channel: req.Channel, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.AlertEventItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.AlertEventItem{
			Id: item.Id, RuleId: item.RuleId, RuleName: item.RuleName, JobId: item.JobId, JobCode: item.JobCode, JobName: item.JobName,
			ExecutionId: item.ExecutionId, EventType: item.EventType, Channel: item.Channel, Receiver: item.Receiver,
			Status: item.Status, RetryCount: item.RetryCount, ScheduledAt: item.ScheduledAt, SentAt: item.SentAt,
			ErrorMessage: item.ErrorMessage, CreatedAt: item.CreatedAt,
		})
	}
	return &v1.AlertEventListRes{Items: items, Total: data.Total}, nil
}

func (c *cJobCenter) AlertEventRetry(ctx context.Context, req *v1.AlertEventRetryReq) (*v1.AlertEventRetryRes, error) {
	err := jobcenterService.JobCenter().AlertEventRetry(ctx, req.Id)
	return &v1.AlertEventRetryRes{}, err
}

func toAPIDependencies(items []jobmodel.JobDependencyInput) []v1.JobDependencyInput {
	result := make([]v1.JobDependencyInput, 0, len(items))
	for _, item := range items {
		result = append(result, v1.JobDependencyInput{JobId: item.JobId, Condition: item.Condition})
	}
	return result
}

func toModelDependencies(items []v1.JobDependencyInput) []jobmodel.JobDependencyInput {
	result := make([]jobmodel.JobDependencyInput, 0, len(items))
	for _, item := range items {
		result = append(result, jobmodel.JobDependencyInput{JobId: item.JobId, Condition: item.Condition})
	}
	return result
}

func toAPIExecutionItem(item jobmodel.ExecutionItem) v1.ExecutionItem {
	return v1.ExecutionItem{Id: item.Id, JobId: item.JobId, JobCode: item.JobCode, JobName: item.JobName, HandlerType: item.HandlerType, TriggerType: item.TriggerType,
		Status: item.Status, Progress: item.Progress, TotalShards: item.TotalShards, SuccessShards: item.SuccessShards, FailedShards: item.FailedShards,
		ScheduledAt: item.ScheduledAt, StartedAt: item.StartedAt, FinishedAt: item.FinishedAt, DurationMs: item.DurationMs, Error: item.Error}
}

func decodeJSONMap(raw json.RawMessage) (map[string]any, error) {
	result := make(map[string]any)
	if len(raw) == 0 || string(raw) == "null" {
		return result, nil
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func currentUserID(ctx context.Context) int64 {
	if request := g.RequestFromCtx(ctx); request != nil {
		return request.GetCtxVar(consts.CtxKeyUserId).Int64()
	}
	return 0
}
