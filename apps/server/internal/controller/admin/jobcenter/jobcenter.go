package jobcenter

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/jobcenter"
	"vogo/internal/consts"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	jobmodel "vogo/internal/model/jobcenter"
	jobcenterService "vogo/internal/service/jobcenter"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/viewtime"
)

var JobCenter = cJobCenter{}

type cJobCenter struct{}

func (c *cJobCenter) TaskEnvironmentOptions(ctx context.Context, _ *v1.TaskEnvironmentOptionsReq) (*v1.TaskEnvironmentOptionsRes, error) {
	data, err := jobcenterService.JobCenter().TaskEnvironmentOptions(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.TaskEnvironmentOption, 0, len(data))
	for _, item := range data {
		items = append(items, v1.TaskEnvironmentOption{
			Id: item.Id, Code: item.Code, Name: item.Name,
			IsDefault: item.IsDefault,
		})
	}
	return &v1.TaskEnvironmentOptionsRes{Items: items}, nil
}

func (c *cJobCenter) TaskAgentConfigurationList(ctx context.Context, req *v1.TaskAgentConfigurationListReq) (*v1.TaskAgentConfigurationListRes, error) {
	data, err := jobcenterService.JobCenter().TaskAgentConfigurationList(ctx, jobmodel.TaskAgentConfigurationListInput{Filters: req.Filters,
		PageInput:     jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		EnvironmentId: req.EnvironmentId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.TaskAgentConfigurationItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.TaskAgentConfigurationItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, EnvironmentId: item.EnvironmentId,
			EnvironmentCode: item.EnvironmentCode, EnvironmentName: item.EnvironmentName,
			RouteStrategy: item.RouteStrategy, BlockStrategy: item.BlockStrategy,
			MaxConcurrency: item.MaxConcurrency,
			Settings:       item.Settings, Revision: item.Revision, Status: item.Status,
		})
	}
	return &v1.TaskAgentConfigurationListRes{Items: items, Total: data.Total}, nil
}

func (c *cJobCenter) TaskAgentConfigurationSave(ctx context.Context, req *v1.TaskAgentConfigurationSaveReq) (*v1.TaskAgentConfigurationSaveRes, error) {
	err := jobcenterService.JobCenter().TaskAgentConfigurationSave(ctx, jobmodel.TaskAgentConfigurationSaveInput{
		Id: req.Id, RouteStrategy: req.RouteStrategy, BlockStrategy: req.BlockStrategy,
		MaxConcurrency: req.MaxConcurrency, Settings: req.Settings,
	})
	return &v1.TaskAgentConfigurationSaveRes{}, err
}

func (c *cJobCenter) TaskAgentConfigurationStatus(ctx context.Context, req *v1.TaskAgentConfigurationStatusReq) (*v1.TaskAgentConfigurationStatusRes, error) {
	err := jobcenterService.JobCenter().TaskAgentConfigurationStatus(ctx, req.Ids, req.Enabled)
	return &v1.TaskAgentConfigurationStatusRes{}, err
}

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

func (c *cJobCenter) JobList(ctx context.Context, req *v1.JobListReq) (*v1.JobListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "job", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, err := jobcenterService.JobCenter().JobList(ctx, jobmodel.JobListInput{Filters: req.Filters,
		PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, EnvironmentId: req.EnvironmentId,
		Status: req.Status, ScheduleType: req.TriggerType,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.JobItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.JobItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, EnvironmentId: item.EnvironmentId, EnvironmentName: item.EnvironmentName, Code: item.Code, Name: item.Name,
			TriggerType: item.ScheduleType, CronExpression: item.CronExpression, Timezone: item.Timezone, IntervalSeconds: item.IntervalSeconds,
			HandlerType: item.HandlerType, RouteStrategy: item.RouteStrategy, BlockStrategy: item.BlockStrategy,
			ApiTriggerEnabled: item.ApiTriggerEnabled, Status: item.Status, NextTriggerAt: viewtime.Format(item.NextTriggerAt), LastTriggeredAt: viewtime.Format(item.LastTriggeredAt)})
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
	return &v1.JobDetailRes{Id: data.Id, EnvironmentId: data.EnvironmentId, AgentSelector: data.AgentSelector, DeptId: data.DeptId, Code: data.Code, Name: data.Name,
		Description: data.Description, TriggerType: data.ScheduleType, CronExpression: data.CronExpression, Timezone: data.Timezone,
		IntervalSeconds: data.IntervalSeconds, MisfirePolicy: data.MisfirePolicy, HandlerType: data.HandlerType,
		HandlerParams: data.HandlerParams, SecretParams: data.SavedSecretParams, RouteStrategy: data.RouteStrategy, BlockStrategy: data.BlockStrategy, TimeoutSeconds: data.TimeoutSeconds,
		RetryCount: data.RetryCount, RetryIntervalSeconds: data.RetryIntervalSeconds, ShardCount: data.ShardCount, MaxConcurrency: data.MaxConcurrency,
		Dependencies: toAPIDependencies(data.Dependencies), ApiTriggerEnabled: data.ApiTriggerEnabled, Status: data.Status, CreatedAt: data.CreatedAt, UpdatedAt: data.UpdatedAt}, nil
}

func (c *cJobCenter) JobSave(ctx context.Context, req *v1.JobSaveReq) (*v1.JobSaveRes, error) {
	id, err := jobcenterService.JobCenter().JobSave(ctx, jobmodel.JobSaveInput{Id: req.Id, EnvironmentId: req.EnvironmentId, AgentSelector: req.AgentSelector, DeptId: req.DeptId, Code: req.Code,
		Name: req.Name, Description: req.Description, ScheduleType: req.TriggerType, CronExpression: req.CronExpression, Timezone: req.Timezone,
		IntervalSeconds: req.IntervalSeconds, MisfirePolicy: req.MisfirePolicy, HandlerType: req.HandlerType,
		HandlerParams: req.HandlerParams, SecretParams: toModelSecretParams(req.SecretParams), RouteStrategy: req.RouteStrategy, BlockStrategy: req.BlockStrategy, TimeoutSeconds: req.TimeoutSeconds,
		RetryCount: req.RetryCount, RetryIntervalSeconds: req.RetryIntervalSeconds, ShardCount: req.ShardCount, MaxConcurrency: req.MaxConcurrency,
		Dependencies: toModelDependencies(req.Dependencies), ApiTriggerEnabled: req.ApiTriggerEnabled, Enabled: req.Enabled})
	return &v1.JobSaveRes{Id: id}, err
}

func (c *cJobCenter) JobDelete(ctx context.Context, req *v1.JobDeleteReq) (*v1.JobDeleteRes, error) {
	err := jobcenterService.JobCenter().JobDelete(ctx, req.Ids)
	return &v1.JobDeleteRes{}, err
}

func (c *cJobCenter) JobStatus(ctx context.Context, req *v1.JobStatusReq) (*v1.JobStatusRes, error) {
	err := jobcenterService.JobCenter().JobStatus(ctx, req.Ids, req.Enabled)
	return &v1.JobStatusRes{}, err
}

func (c *cJobCenter) JobTrigger(ctx context.Context, req *v1.JobTriggerReq) (*v1.JobTriggerRes, error) {
	data, err := jobcenterService.JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: req.Id, RequestId: req.RequestId, Params: req.Params, Source: "manual", OperatorId: currentUserID(ctx)})
	if err != nil {
		return nil, err
	}
	return &v1.JobTriggerRes{ExecutionId: data.ExecutionId}, nil
}

func (c *cJobCenter) ExecutionList(ctx context.Context, req *v1.ExecutionListReq) (*v1.ExecutionListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	data, err := jobcenterService.JobCenter().ExecutionList(ctx, jobmodel.ExecutionListInput{PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		JobId: req.JobId, Status: req.Status, TriggerType: req.TriggerType, StartedFrom: req.StartedFrom, StartedTo: req.StartedTo})
	if err != nil {
		return nil, err
	}
	items := make([]v1.ExecutionItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, toAPIExecutionItem(item))
	}
	return &v1.ExecutionListRes{Items: items, Total: data.Total, TotalCapped: data.TotalCapped}, nil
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
			Status: item.Status, CurrentAttempt: item.CurrentAttempt, AttemptCount: item.AttemptCount, AgentId: item.AgentId, AgentName: item.AgentName, StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt), Error: item.Error})
	}
	return &v1.ExecutionDetailRes{ExecutionItem: toAPIExecutionItem(data.ExecutionItem), TriggerParams: triggerParams, Result: result, Shards: shards, Attempts: toAPIExecutionAttemptItems(data.Attempts)}, nil
}

func (c *cJobCenter) ExecutionShardAttempts(ctx context.Context, req *v1.ExecutionShardAttemptsReq) (*v1.ExecutionShardAttemptsRes, error) {
	data, err := jobcenterService.JobCenter().ExecutionShardAttempts(ctx, jobmodel.ExecutionShardAttemptsInput{PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		ExecutionId: req.ExecutionId, ShardId: req.ShardId})
	if err != nil {
		return nil, err
	}
	return &v1.ExecutionShardAttemptsRes{Items: toAPIExecutionAttemptItems(data.Items), Total: data.Total}, nil
}

func toAPIExecutionAttemptItems(items []jobmodel.ExecutionAttemptItem) []v1.ExecutionAttemptItem {
	attempts := make([]v1.ExecutionAttemptItem, 0, len(items))
	for _, item := range items {
		attempts = append(attempts, v1.ExecutionAttemptItem{Id: item.Id, ExecutionId: item.ExecutionId, ShardId: item.ShardId, AgentId: item.AgentId,
			AttemptNo: item.AttemptNo, Status: item.Status, DispatchedAt: viewtime.Format(item.DispatchedAt), StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt), DurationMs: item.DurationMs, Error: item.Error})
	}
	return attempts
}

func (c *cJobCenter) ExecutionShardResult(ctx context.Context, req *v1.ExecutionShardResultReq) (*v1.ExecutionShardResultRes, error) {
	data, err := jobcenterService.JobCenter().ExecutionShardResult(ctx, req.ExecutionId, req.ShardId)
	if err != nil {
		return nil, err
	}
	result, err := decodeJSONMap(data.Result)
	if err != nil {
		return nil, err
	}
	return &v1.ExecutionShardResultRes{ShardId: data.ShardId, ShardIndex: data.ShardIndex, Status: data.Status, Result: result}, nil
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

const (
	// executionLogStreamHeartbeat 是执行日志推送的心跳间隔：每次心跳都复核一次会话，并让前端重新拉取一次日志。
	executionLogStreamHeartbeat = 10 * time.Second
	// executionLogSnapshotMinInterval 是同一条推送连接两次日志变化通知的最小间隔。多个 Agent 并行写日志时每秒会有十几次通知，
	// 前端每次都会读取详情和日志；合并后每个执行每秒最多推送一次，期间到达的通知在间隔结束时补推一次。
	executionLogSnapshotMinInterval = time.Second
)

func (c *cJobCenter) ExecutionLogStream(ctx context.Context, req *v1.ExecutionLogStreamReq) (*v1.ExecutionLogStreamRes, error) {
	r := g.RequestFromCtx(ctx)
	sessionId := r.GetCtxVar(consts.CtxKeySessionId).String()
	sessionVersion := r.GetCtxVar(consts.CtxKeySessionVersion).Int64()
	events, unsubscribe, err := jobcenterService.JobCenter().SubscribeExecutionLogs(ctx, req.ExecutionId)
	if err != nil {
		return nil, err
	}
	defer unsubscribe()
	err = serveExecutionLogStream(ctx, r, events, executionLogStreamHeartbeat, func(ctx context.Context) error {
		return systemsession.ValidateAdminStreamSession(ctx, sessionId, sessionVersion)
	})
	return &v1.ExecutionLogStreamRes{}, err
}

// serveExecutionLogStream 持续推送执行日志变化，直到客户端断开或心跳复核发现会话失效（返回该错误，连接随之结束）。
// 推送只通知前端重新拉取，日志内容由按权限读取的日志接口返回；变化通知按 executionLogSnapshotMinInterval 合并。
func serveExecutionLogStream(ctx context.Context, r *ghttp.Request, events <-chan struct{}, interval time.Duration, validate func(context.Context) error) error {
	r.Response.Header().Set("Content-Type", "text/event-stream")
	r.Response.Header().Set("Cache-Control", "no-cache")
	r.Response.Header().Set("Connection", "keep-alive")
	r.Response.Header().Set("X-Accel-Buffering", "no")
	heartbeat := time.NewTicker(interval)
	defer heartbeat.Stop()
	deferred := time.NewTimer(executionLogSnapshotMinInterval)
	deferred.Stop()
	defer deferred.Stop()
	pending := false
	var lastSnapshot time.Time
	writeSnapshot := func() {
		r.Response.Write("event: snapshot\ndata: {}\n\n")
		r.Response.Flush()
		lastSnapshot = time.Now()
		if pending {
			pending = false
			deferred.Stop()
		}
	}
	writeSnapshot()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-events:
			if pending {
				continue
			}
			if wait := executionLogSnapshotMinInterval - time.Since(lastSnapshot); wait > 0 {
				pending = true
				deferred.Reset(wait)
				continue
			}
			writeSnapshot()
		case <-deferred.C:
			if pending {
				writeSnapshot()
			}
		case <-heartbeat.C:
			if err := validate(ctx); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			writeSnapshot()
		}
	}
}

func (c *cJobCenter) AlertRuleList(ctx context.Context, req *v1.AlertRuleListReq) (*v1.AlertRuleListRes, error) {
	data, err := jobcenterService.JobCenter().AlertRuleList(ctx, jobmodel.AlertRuleListInput{PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, JobId: req.JobId, Status: req.Status})
	if err != nil {
		return nil, err
	}
	items := make([]v1.AlertRuleItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.AlertRuleItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, JobId: item.JobId, JobName: item.JobName, EventTypes: item.EventTypes,
			Channel: item.Channel, Receivers: item.Receivers, CooldownSeconds: item.CooldownSeconds, Status: item.Status})
	}
	return &v1.AlertRuleListRes{Items: items, Total: data.Total}, nil
}

func (c *cJobCenter) AlertRuleSave(ctx context.Context, req *v1.AlertRuleSaveReq) (*v1.AlertRuleSaveRes, error) {
	id, err := jobcenterService.JobCenter().AlertRuleSave(ctx, jobmodel.AlertRuleSaveInput{Id: req.Id, Name: req.Name, JobId: req.JobId,
		EventTypes: req.EventTypes, Channel: req.Channel, Receivers: req.Receivers, CooldownSeconds: req.CooldownSeconds, Enabled: req.Enabled})
	return &v1.AlertRuleSaveRes{Id: id}, err
}

func (c *cJobCenter) AlertRuleDelete(ctx context.Context, req *v1.AlertRuleDeleteReq) (*v1.AlertRuleDeleteRes, error) {
	err := jobcenterService.JobCenter().AlertRuleDelete(ctx, req.Ids)
	return &v1.AlertRuleDeleteRes{}, err
}

func (c *cJobCenter) AlertRuleStatus(ctx context.Context, req *v1.AlertRuleStatusReq) (*v1.AlertRuleStatusRes, error) {
	err := jobcenterService.JobCenter().AlertRuleStatus(ctx, req.Ids, req.Enabled)
	return &v1.AlertRuleStatusRes{}, err
}

func (c *cJobCenter) AlertEventList(ctx context.Context, req *v1.AlertEventListReq) (*v1.AlertEventListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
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
	return &v1.AlertEventListRes{Items: items, Total: data.Total, TotalCapped: data.TotalCapped}, nil
}

func (c *cJobCenter) AlertEventRetry(ctx context.Context, req *v1.AlertEventRetryReq) (*v1.AlertEventRetryRes, error) {
	err := jobcenterService.JobCenter().BatchAlertEventRetry(ctx, req.Ids)
	return &v1.AlertEventRetryRes{}, err
}

func (c *cJobCenter) AlertEventCancel(ctx context.Context, req *v1.AlertEventCancelReq) (*v1.AlertEventCancelRes, error) {
	err := jobcenterService.JobCenter().AlertEventCancel(ctx, req.Ids, req.PendingOnly)
	return &v1.AlertEventCancelRes{}, err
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
		ScheduledAt: viewtime.Format(item.ScheduledAt), StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt), DurationMs: item.DurationMs, Error: item.Error}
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

func toModelSecretParams(items []v1.JobSecretParamInput) []jobmodel.JobSecretParamInput {
	result := make([]jobmodel.JobSecretParamInput, 0, len(items))
	for _, item := range items {
		result = append(result, jobmodel.JobSecretParamInput{Name: item.Name, Value: item.Value})
	}
	return result
}

func (c *cJobCenter) JobScriptList(ctx context.Context, req *v1.JobScriptListReq) (*v1.JobScriptListRes, error) {
	data, err := jobcenterService.JobCenter().JobScriptList(ctx, req.EnvironmentId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.JobScriptItem, 0, len(data))
	for _, item := range data {
		params := make([]v1.JobScriptParam, 0, len(item.Spec.Params))
		for _, param := range item.Spec.Params {
			params = append(params, v1.JobScriptParam{
				Name: param.Name, Type: param.Type, Required: param.Required, Description: param.Description,
				MaxLength: param.MaxLength, Min: param.Min, Max: param.Max, Enum: append([]string{}, param.Enum...), Pattern: param.Pattern,
			})
		}
		items = append(items, v1.JobScriptItem{
			Type: item.Spec.Type, Name: item.Spec.Name, Description: item.Spec.Description, TimeoutSeconds: item.Spec.TimeoutSeconds,
			Params: params, Digest: item.Spec.Digest, AgentCount: item.AgentCount,
		})
	}
	return &v1.JobScriptListRes{Items: items}, nil
}
