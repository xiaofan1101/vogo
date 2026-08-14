package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	"vogo/utility"
)

var (
	errJobUnavailable                = errors.New("job unavailable")
	errRuntimeEnvironmentUnavailable = errors.New("runtime environment unavailable")
)

func normalizedJSONObject(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}

func loadTaskConfigurationTx(
	ctx context.Context,
	tx gdb.TX,
	tenantID string,
	environmentID int64,
	lock bool,
) (*entity.AgentConfiguration, error) {
	environmentQuery := tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(ctx).
		Fields("id").Where(do.AgentRuntimeEnvironment{
		Id: environmentID, TenantId: tenantID, Status: jobmodel.StatusEnabled,
	}).Where("deleted_at IS NULL")
	if lock {
		environmentQuery = environmentQuery.LockUpdate()
	}
	var environment entity.AgentRuntimeEnvironment
	if err := optionalScanError(environmentQuery.Scan(&environment)); err != nil {
		return nil, err
	}
	if environment.Id == 0 {
		return nil, businessErrorWrap(errRuntimeEnvironmentUnavailable, "运行环境不存在或未启用")
	}
	configurationQuery := tx.Model(dao.AgentConfiguration.Table()).Ctx(ctx).
		Where(do.AgentConfiguration{
			TenantId: tenantID, RuntimeEnvironmentId: environmentID, AgentType: agentmodel.AgentTypeTask,
			Status: jobmodel.StatusEnabled,
		}).Where("deleted_at IS NULL")
	if lock {
		configurationQuery = configurationQuery.LockUpdate()
	}
	var configuration entity.AgentConfiguration
	if err := optionalScanError(configurationQuery.Scan(&configuration)); err != nil {
		return nil, err
	}
	if configuration.Id == 0 {
		return nil, businessErrorWrap(errRuntimeEnvironmentUnavailable, "运行环境未启用 Task Agent 配置")
	}
	return &configuration, nil
}

func definitionSnapshot(key []byte, tenantID string, job entity.JobDefinition, effectiveRoute string) (map[string]any, error) {
	handlerParams := map[string]any{}
	if job.HandlerParams != nil {
		var err error
		handlerParams, _, err = jobpayload.DecryptJSONObject(key, tenantID, job.Id, jobpayload.PurposeJobHandlerParams, job.HandlerParams.Map())
		if err != nil {
			return nil, err
		}
	}
	encryptedHandlerParams, err := jobpayload.EncryptJSONObject(key, tenantID, job.Id, jobpayload.PurposeExecutionHandlerParams, handlerParams)
	if err != nil {
		return nil, err
	}
	agentSelector := map[string]any{}
	if job.AgentSelector != nil {
		agentSelector = job.AgentSelector.Map()
	}
	return map[string]any{
		"id": job.Id, "runtimeEnvironmentId": job.RuntimeEnvironmentId, "deptId": job.DeptId, "createdBy": job.CreatedBy,
		"code": job.Code, "name": job.Name, "description": job.Description,
		"scheduleType": job.ScheduleType, "cronExpression": job.CronExpression, "timezone": job.Timezone,
		"intervalSeconds": job.IntervalSeconds, "misfirePolicy": job.MisfirePolicy,
		"handlerType": job.HandlerType, "handlerName": job.HandlerName, "handlerParams": encryptedHandlerParams,
		"agentSelector": agentSelector,
		"routeStrategy": effectiveRoute, "blockStrategy": job.BlockStrategy,
		"timeoutSeconds": job.TimeoutSeconds, "retryCount": job.RetryCount,
		"retryIntervalSeconds": job.RetryIntervalSeconds, "shardCount": job.ShardCount,
		"maxConcurrency": job.MaxConcurrency, "version": job.Version,
	}, nil
}

func (s *Service) Trigger(ctx context.Context, input jobmodel.JobTriggerInput) (*jobmodel.JobTriggerOutput, error) {
	if err := validateTriggerParams(input.Params); err != nil {
		return nil, err
	}
	tenantId := tenantIdFromContext(ctx)
	row, err := ensureJobAccess(ctx, tenantId, input.Id)
	if err != nil {
		return nil, err
	}
	if err = ensureScriptJobPermission(ctx, row.HandlerType); err != nil {
		return nil, err
	}
	if input.Source == "" {
		input.Source = "manual"
	}
	return s.triggerJob(ctx, tenantId, input.Id, input.Source, input.RequestId, input.Params, input.ParentId, input.OperatorId, nil, true, true)
}

func (s *Service) triggerJob(
	ctx context.Context,
	tenantId string,
	jobId int64,
	triggerType string,
	requestId string,
	params map[string]any,
	parentExecutionId int64,
	requestedBy int64,
	scheduledAt *time.Time,
	requireEnabled bool,
	requireScriptPermission bool,
) (*jobmodel.JobTriggerOutput, error) {
	var output jobmodel.JobTriggerOutput
	err := s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		if requireScriptPermission {
			var job entity.JobDefinition
			if scanErr := optionalScanError(tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
				Fields("id,handler_type").Where(do.JobDefinition{Id: jobId, TenantId: tenantId}).
				Where("deleted_at IS NULL").LockUpdate().Scan(&job)); scanErr != nil {
				return scanErr
			}
			if job.Id == 0 {
				return permissionError("任务不存在或无权访问")
			}
			if permissionErr := ensureScriptJobPermission(txCtx, job.HandlerType); permissionErr != nil {
				return permissionErr
			}
		}
		created, err := s.triggerJobTx(txCtx, tx, tenantId, jobId, triggerType, requestId, params, parentExecutionId, requestedBy, scheduledAt, requireEnabled)
		if created != nil {
			output = *created
		}
		return err
	})
	return &output, err
}

func (s *Service) triggerJobTx(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	jobId int64,
	triggerType string,
	requestId string,
	params map[string]any,
	parentExecutionId int64,
	requestedBy int64,
	scheduledAt *time.Time,
	requireEnabled bool,
) (*jobmodel.JobTriggerOutput, error) {
	output := &jobmodel.JobTriggerOutput{}
	var job entity.JobDefinition
	model := tx.Model(dao.JobDefinition.Table()).Ctx(ctx).Where(do.JobDefinition{Id: jobId, TenantId: tenantId}).Where("deleted_at IS NULL").LockUpdate()
	if requireEnabled {
		model = model.Where("status", jobmodel.StatusEnabled)
	}
	if err := model.Scan(&job); err != nil {
		if isNoAssignmentError(err) {
			return nil, businessErrorWrap(errJobUnavailable, "任务不存在或未启用")
		}
		return nil, err
	}
	if job.Id == 0 {
		return nil, businessErrorWrap(errJobUnavailable, "任务不存在或未启用")
	}
	configuration, err := loadTaskConfigurationTx(ctx, tx, tenantId, job.RuntimeEnvironmentId, false)
	if err != nil {
		return nil, err
	}
	if err := validateTrustedJobExecution(job.HandlerType, configuration.TrustedExecution, true, false); err != nil {
		return nil, err
	}
	blockStrategy := job.BlockStrategy
	if blockStrategy == "" || blockStrategy == "inherit" {
		blockStrategy = configuration.BlockStrategy
	}
	if blockStrategy == "serial" {
		job.MaxConcurrency = 1
	}
	requestId = strings.TrimSpace(requestId)
	if requestId == "" {
		requestId = fmt.Sprintf("%d", utility.GenID())
	}
	triggerKey := triggerType + ":" + fmt.Sprintf("%d", job.Id) + ":" + requestId
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantId+":"+triggerKey); err != nil {
		return nil, err
	}
	var existing struct {
		Id int64 `json:"id"`
	}
	if err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Fields("id").Where(do.JobExecution{TenantId: tenantId, TriggerKey: triggerKey}).Where("deleted_at IS NULL").Scan(&existing); err != nil {
		if !isNoAssignmentError(err) {
			return nil, err
		}
	}
	if existing.Id > 0 {
		output.ExecutionId = existing.Id
		return output, nil
	}
	var activeIds []int64
	if err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Fields("id").Where(do.JobExecution{TenantId: tenantId, JobId: job.Id}).WhereIn("status", []string{"queued", "dispatching", "running", "cancelling"}).Where("deleted_at IS NULL").Order("id ASC").Scan(&activeIds); err != nil {
		return nil, err
	}
	if len(activeIds) > 0 && blockStrategy == "cover_early" {
		if _, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Where("tenant_id=? AND id IN(?)", tenantId, activeIds).Data(do.JobExecution{Status: jobmodel.ExecutionStatusCancelling}).Update(); err != nil {
			return nil, err
		}
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Where("tenant_id=? AND execution_id IN(?)", tenantId, activeIds).WhereIn("status", []string{"dispatching", "running"}).Data(do.JobExecutionAttempt{Status: jobmodel.ExecutionStatusCancelling}).Update(); err != nil {
			return nil, err
		}
		if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Where("tenant_id=? AND execution_id IN(?)", tenantId, activeIds).
			WhereIn("status", []string{jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning}).Data(do.JobExecutionShard{
			Status: jobmodel.ExecutionStatusCancelling, ErrorMessage: "covered by a later execution",
		}).Update(); err != nil {
			return nil, err
		}
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Where("tenant_id=? AND execution_id IN(?)", tenantId, activeIds).Where("status", jobmodel.ExecutionStatusQueued).Data(do.JobExecutionAttempt{
			Status: jobmodel.ExecutionStatusCancelled, FinishedAt: gtime.Now(), ErrorMessage: "covered by a later execution",
		}).Update(); err != nil {
			return nil, err
		}
		if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Where("tenant_id=? AND execution_id IN(?)", tenantId, activeIds).
			Where("status", jobmodel.ExecutionStatusQueued).Data(do.JobExecutionShard{
			Status: jobmodel.ExecutionStatusCancelled, FinishedAt: gtime.Now(), ErrorMessage: "covered by a later execution",
		}).Update(); err != nil {
			return nil, err
		}
		for _, activeID := range activeIds {
			if _, _, err := s.finalizeTerminalExecution(ctx, tx, tenantId, activeID, "covered by a later execution", time.Now().UTC()); err != nil {
				return nil, err
			}
		}
	}
	output.ExecutionId = utility.GenID()
	executionStatus := jobmodel.ExecutionStatusQueued
	if len(activeIds) > 0 && blockStrategy == "discard_later" {
		executionStatus = jobmodel.ExecutionStatusSkipped
	}
	totalShards := job.ShardCount
	if totalShards < 1 {
		totalShards = 1
	}
	if executionStatus == jobmodel.ExecutionStatusSkipped {
		totalShards = 1
	}
	now := gtime.Now()
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, err
	}
	snapshot, err := definitionSnapshot(key, tenantId, job, effectiveRouteStrategy(job.RouteStrategy, configuration.RouteStrategy))
	if err != nil {
		return nil, err
	}
	encryptedTriggerParams, err := jobpayload.EncryptJSONObject(key, tenantId, job.Id, jobpayload.PurposeTriggerParams, normalizedJSONObject(params))
	if err != nil {
		return nil, err
	}
	data := do.JobExecution{
		Id: output.ExecutionId, TenantId: tenantId, JobId: job.Id, RuntimeEnvironmentId: job.RuntimeEnvironmentId,
		JobCode: job.Code, JobName: job.Name, TriggerType: triggerType,
		TriggerKey: triggerKey, Status: executionStatus, DefinitionSnapshot: gjson.New(snapshot), TriggerParams: gjson.New(encryptedTriggerParams),
		Result: gjson.New(map[string]any{}), TotalShards: totalShards, TriggeredAt: now, RequestedBy: requestedBy,
		TraceId: traceIdFromContext(ctx), CreatedBy: requestedBy, UpdatedBy: requestedBy,
	}
	if parentExecutionId > 0 {
		data.ParentExecutionId = parentExecutionId
	}
	if scheduledAt != nil {
		data.ScheduledAt = gtime.NewFromTime(*scheduledAt)
	}
	if executionStatus == jobmodel.ExecutionStatusSkipped {
		data.Status = jobmodel.ExecutionStatusQueued
		data.ErrorMessage = "blocked by discard_later strategy"
	}
	if _, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Data(data).Insert(); err != nil {
		return nil, err
	}
	if executionStatus == jobmodel.ExecutionStatusSkipped {
		shardID, attemptID := utility.GenID(), utility.GenID()
		if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Data(do.JobExecutionShard{
			Id: shardID, TenantId: tenantId, ExecutionId: output.ExecutionId, ShardIndex: 0, ShardTotal: 1,
			ShardParam: gjson.New(map[string]any{"index": 0, "total": 1}), Status: jobmodel.ExecutionStatusSkipped,
			CurrentAttempt: 1, Result: gjson.New(map[string]any{}), ErrorMessage: data.ErrorMessage, FinishedAt: now,
			CreatedBy: requestedBy, UpdatedBy: requestedBy,
		}).Insert(); err != nil {
			return nil, err
		}
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Data(do.JobExecutionAttempt{
			Id: attemptID, TenantId: tenantId, ExecutionId: output.ExecutionId, ShardId: shardID, AttemptNo: 1,
			Status: jobmodel.ExecutionStatusSkipped, AvailableAt: now, LeaseToken: 0, Retryable: false,
			Result: gjson.New(map[string]any{}), ErrorMessage: data.ErrorMessage, FinishedAt: now,
			CreatedBy: requestedBy, UpdatedBy: requestedBy,
		}).Insert(); err != nil {
			return nil, err
		}
		if _, _, err := s.finalizeTerminalExecution(ctx, tx, tenantId, output.ExecutionId, "blocked by discard_later strategy", now.Time); err != nil {
			return nil, err
		}
		return output, nil
	}
	preferredAgents, routeStrategy, err := s.routeAgents(ctx, tx, tenantId, job, *configuration, totalShards, triggerKey)
	if err != nil {
		return nil, err
	}
	if routeStrategy == "sharding_broadcast" && len(preferredAgents) > 0 {
		totalShards = len(preferredAgents)
		if _, err = tx.Model(dao.JobExecution.Table()).Ctx(ctx).Where(do.JobExecution{Id: output.ExecutionId, TenantId: tenantId}).Data(do.JobExecution{TotalShards: totalShards}).Update(); err != nil {
			return nil, err
		}
	}
	for shardIndex := 0; shardIndex < totalShards; shardIndex++ {
		shardId, attemptId := utility.GenID(), utility.GenID()
		preferredAgentId := int64(0)
		if len(preferredAgents) > 0 {
			preferredAgentId = preferredAgents[shardIndex%len(preferredAgents)]
		}
		if _, err = tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Data(do.JobExecutionShard{
			Id: shardId, TenantId: tenantId, ExecutionId: output.ExecutionId, ShardIndex: shardIndex, ShardTotal: totalShards,
			ShardParam: gjson.New(map[string]any{"index": shardIndex, "total": totalShards}), PreferredAgentId: preferredAgentId,
			Status: jobmodel.ExecutionStatusQueued, CurrentAttempt: 1, CreatedBy: requestedBy, UpdatedBy: requestedBy,
		}).Insert(); err != nil {
			return nil, err
		}
		if _, err = tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Data(do.JobExecutionAttempt{
			Id: attemptId, TenantId: tenantId, ExecutionId: output.ExecutionId, ShardId: shardId, AttemptNo: 1,
			Status: jobmodel.ExecutionStatusQueued, AvailableAt: now, LeaseToken: 0, Retryable: true, Result: gjson.New(map[string]any{}),
			CreatedBy: requestedBy, UpdatedBy: requestedBy,
		}).Insert(); err != nil {
			return nil, err
		}
	}
	_, err = tx.Model(dao.JobDefinition.Table()).Ctx(ctx).Where(do.JobDefinition{Id: job.Id, TenantId: tenantId}).Data(do.JobDefinition{LastTriggeredAt: now}).Update()
	if err != nil {
		return nil, err
	}
	return output, nil
}

func (s *Service) routeAgents(ctx context.Context, tx gdb.TX, tenantId string, job entity.JobDefinition, configuration entity.AgentConfiguration, shardCount int, hashKey string) ([]int64, string, error) {
	route := effectiveRouteStrategy(job.RouteStrategy, configuration.RouteStrategy)
	var rows []struct {
		Id             int64       `json:"id"`
		TotalSlots     int         `json:"total_slots"`
		AvailableSlots int         `json:"available_slots"`
		Running        int         `json:"running"`
		DispatchCount  int64       `json:"dispatch_count"`
		LastAssignedAt *gtime.Time `json:"last_assigned_at"`
	}
	selector := "{}"
	if job.AgentSelector != nil {
		selector = job.AgentSelector.String()
	}
	err := tx.Model(dao.AgentNode.Table()).Ctx(ctx).As("a").Fields(`a.id,a.total_slots,a.available_slots,
		(SELECT COUNT(*) FROM job_execution_attempt x WHERE x.tenant_id=a.tenant_id AND x.agent_id=a.id AND x.status IN ('dispatching','running','cancelling') AND x.deleted_at IS NULL) AS running,
		(SELECT COUNT(*) FROM job_execution_attempt x WHERE x.tenant_id=a.tenant_id AND x.agent_id=a.id AND x.deleted_at IS NULL) AS dispatch_count,
		(SELECT MAX(x.dispatched_at) FROM job_execution_attempt x WHERE x.tenant_id=a.tenant_id AND x.agent_id=a.id AND x.deleted_at IS NULL) AS last_assigned_at`).
		Where(do.AgentNode{TenantId: tenantId, RuntimeEnvironmentId: job.RuntimeEnvironmentId, AgentType: "task", Status: "online"}).
		Where("a.deleted_at IS NULL").
		Where("a.capabilities @> jsonb_build_array(CAST(? AS text))", job.HandlerType).
		Where("a.labels @> ?::jsonb", selector).
		Order("a.id ASC").Scan(&rows)
	if err != nil {
		return nil, route, err
	}
	candidates := make([]AgentCandidate, 0, len(rows))
	var dispatchCursor uint64
	for _, row := range rows {
		if routeAgentEligibleForPlanning(route, row.AvailableSlots) {
			candidates = append(candidates, AgentCandidate{ID: row.Id, Online: true, Capacity: row.TotalSlots, AvailableSlots: row.AvailableSlots, Running: row.Running, DispatchCount: row.DispatchCount, LastAssignedAt: row.LastAssignedAt})
		}
	}
	queuedShardCount, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).As("s").
		InnerJoin(dao.JobExecution.Table()+" e", "e.id=s.execution_id AND e.tenant_id=s.tenant_id").
		Where("s.tenant_id", tenantId).Where("e.runtime_environment_id", job.RuntimeEnvironmentId).Where("s.deleted_at IS NULL").Count()
	if err != nil {
		return nil, route, err
	}
	dispatchCursor = uint64(queuedShardCount)
	if route == "sharding_broadcast" {
		selected := SelectAgents(route, candidates, hashKey, 0)
		ids := make([]int64, 0, len(selected))
		for _, candidate := range selected {
			ids = append(ids, candidate.ID)
		}
		return ids, route, nil
	}
	ids := make([]int64, 0, shardCount)
	for index := 0; index < shardCount; index++ {
		selected := SelectAgents(route, candidates, fmt.Sprintf("%s:%d", hashKey, index), dispatchCursor+uint64(index))
		if len(selected) > 0 {
			ids = append(ids, selected[0].ID)
		}
	}
	return ids, route, nil
}

func effectiveRouteStrategy(jobRoute, configurationRoute string) string {
	if jobRoute == "" || jobRoute == "inherit" {
		return configurationRoute
	}
	return jobRoute
}

func routeAgentEligibleForPlanning(route string, availableSlots int) bool {
	return route == "sharding_broadcast" || availableSlots > 0
}
