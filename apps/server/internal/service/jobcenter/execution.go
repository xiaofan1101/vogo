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
	"vogo/internal/library/envelope"
	"vogo/internal/library/observability"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

// 阻塞策略结束执行时写进 error_message 的原因编码（见 scheduler.go 的说明）。
const (
	coveredByLaterExecutionReason = "job.reason_covered_by_later"
	discardLaterReason            = "job.reason_discard_later"
)

var (
	errJobUnavailable                = errors.New("job unavailable")
	errRuntimeEnvironmentUnavailable = errors.New("runtime environment unavailable")
	// errScriptDependentNotAllowed：依赖链的触发来源不能执行脚本或命令类任务，跳过这个子任务。
	errScriptDependentNotAllowed = errors.New("script dependent not allowed by the trigger origin")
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
	})
	if lock {
		environmentQuery = environmentQuery.LockUpdate()
	}
	var environment entity.AgentRuntimeEnvironment
	if err := optionalScanError(environmentQuery.Scan(&environment)); err != nil {
		return nil, err
	}
	if environment.Id == 0 {
		return nil, businessErrorWrap(errRuntimeEnvironmentUnavailable, "job.environment_unavailable")
	}
	configurationQuery := tx.Model(dao.AgentConfiguration.Table()).Ctx(ctx).
		Where(do.AgentConfiguration{
			TenantId: tenantID, RuntimeEnvironmentId: environmentID, AgentType: agentmodel.AgentTypeTask,
			Status: jobmodel.StatusEnabled,
		})
	if lock {
		configurationQuery = configurationQuery.LockUpdate()
	}
	var configuration entity.AgentConfiguration
	if err := optionalScanError(configurationQuery.Scan(&configuration)); err != nil {
		return nil, err
	}
	if configuration.Id == 0 {
		return nil, businessErrorWrap(errRuntimeEnvironmentUnavailable, "job.environment_agent_config_disabled")
	}
	return &configuration, nil
}

// definitionSnapshot 复制执行需要的任务定义字段，写进每次执行。只在任务详情展示的描述不进入快照；
// 加密参数的值（job_definition.secret_params）也不进入快照，handlerParams 里只有它们的名字，分配执行时再从任务配置取。
func definitionSnapshot(job entity.JobDefinition, effectiveRoute string) map[string]any {
	handlerParams := map[string]any{}
	if job.HandlerParams != nil {
		handlerParams = job.HandlerParams.Map()
	}
	agentSelector := map[string]any{}
	if job.AgentSelector != nil {
		agentSelector = job.AgentSelector.Map()
	}
	return map[string]any{
		"id": job.Id, "runtimeEnvironmentId": job.RuntimeEnvironmentId, "deptId": job.DeptId, "createdBy": job.CreatedBy,
		"code": job.Code, "name": job.Name,
		"scheduleType": job.ScheduleType, "cronExpression": job.CronExpression, "timezone": job.Timezone,
		"intervalSeconds": job.IntervalSeconds, "misfirePolicy": job.MisfirePolicy,
		"handlerType": job.HandlerType, "handlerParams": handlerParams,
		"agentSelector": agentSelector,
		"routeStrategy": effectiveRoute, "blockStrategy": job.BlockStrategy,
		"timeoutSeconds": job.TimeoutSeconds, "retryCount": job.RetryCount,
		"retryIntervalSeconds": job.RetryIntervalSeconds, "shardCount": job.ShardCount,
		"maxConcurrency": job.MaxConcurrency, "version": job.Version,
	}
}

func (s *Service) Trigger(ctx context.Context, input jobmodel.JobTriggerInput) (*jobmodel.JobTriggerOutput, error) {
	if err := validateTriggerParams(input.Params); err != nil {
		return nil, err
	}
	if err := validateTriggerRequestId(input.RequestId); err != nil {
		return nil, err
	}
	tenantId := tenantIdFromContext(ctx)
	if _, err := authorizeJobTrigger(ctx, tenantId, input.Id); err != nil {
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
		if err := lockTenantJobQuotaTx(txCtx, tx, tenantId); err != nil {
			return err
		}
		if requireScriptPermission {
			var job entity.JobDefinition
			if scanErr := optionalScanError(tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
				Fields("id,handler_type").Where(do.JobDefinition{Id: jobId, TenantId: tenantId}).
				LockUpdate().Scan(&job)); scanErr != nil {
				return scanErr
			}
			if job.Id == 0 {
				return permissionError("job.job_not_found_or_forbidden")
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
	model := tx.Model(dao.JobDefinition.Table()).Ctx(ctx).Where(do.JobDefinition{Id: jobId, TenantId: tenantId}).LockUpdate()
	if requireEnabled {
		model = model.Where("status", jobmodel.StatusEnabled)
	}
	if err := model.Scan(&job); err != nil {
		if isNoAssignmentError(err) {
			return nil, businessErrorWrap(errJobUnavailable, "job.job_unavailable")
		}
		return nil, err
	}
	if job.Id == 0 {
		return nil, businessErrorWrap(errJobUnavailable, "job.job_unavailable")
	}
	configuration, err := loadTaskConfigurationTx(ctx, tx, tenantId, job.RuntimeEnvironmentId, false)
	if err != nil {
		return nil, err
	}
	scriptDependentsAllowed, err := s.triggerOriginAllowsScripts(ctx, tx, tenantId, triggerType, requestedBy, parentExecutionId)
	if err != nil {
		return nil, err
	}
	if triggerType == "parent" && isScriptHandler(job.HandlerType) && !scriptDependentsAllowed {
		return nil, businessErrorWrap(errScriptDependentNotAllowed, "job.dependency_script_skipped")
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
		requestId = fmt.Sprintf("%d", snowflake.GenID())
	}
	triggerKey := triggerType + ":" + fmt.Sprintf("%d", job.Id) + ":" + requestId
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantId+":"+triggerKey); err != nil {
		return nil, err
	}
	var existing struct {
		Id int64 `json:"id"`
	}
	if err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Fields("id").Where(do.JobExecution{TenantId: tenantId, TriggerKey: triggerKey}).Scan(&existing); err != nil {
		if !isNoAssignmentError(err) {
			return nil, err
		}
	}
	if existing.Id > 0 {
		output.ExecutionId = existing.Id
		output.Reused = true
		return output, nil
	}
	// 单列结果按值数组读取；Scan 到 []int64 会得到零值 ID，覆盖策略随后会去结算不存在的执行。
	activeValues, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Fields("id").Where(do.JobExecution{TenantId: tenantId, JobId: job.Id}).WhereIn("status", activeExecutionStatuses).Order("id ASC").Array()
	if err != nil {
		return nil, err
	}
	activeIds := make([]int64, 0, len(activeValues))
	for _, value := range activeValues {
		activeIds = append(activeIds, value.Int64())
	}
	executionStatus := jobmodel.ExecutionStatusQueued
	if len(activeIds) > 0 && blockStrategy == "discard_later" {
		executionStatus = jobmodel.ExecutionStatusSkipped
	}
	totalShards := max(job.ShardCount, 1)
	var preferredAgents []int64
	if executionStatus == jobmodel.ExecutionStatusSkipped {
		totalShards = 1
		// 跳过记录同样带快照和触发参数落库，并参与告警和依赖触发，因此同样计入新建执行的速率配额。
		if err = ensureTenantExecutionRateTx(ctx, tx, tenantId, totalShards); err != nil {
			return nil, err
		}
	} else {
		// 路由和配额检查只读数据，放在覆盖旧执行和写入之前：被配额拒绝时本事务不留下任何修改。
		var routeStrategy string
		preferredAgents, routeStrategy, err = s.routeAgents(ctx, tx, tenantId, job, *configuration, totalShards, triggerKey)
		if err != nil {
			return nil, err
		}
		if routeStrategy == "sharding_broadcast" && len(preferredAgents) > 0 {
			totalShards = len(preferredAgents)
		}
		if err = ensureTenantJobQuotaTx(ctx, tx, tenantId, totalShards); err != nil {
			return nil, err
		}
		if err = ensureTenantExecutionRateTx(ctx, tx, tenantId, totalShards); err != nil {
			return nil, err
		}
	}
	if len(activeIds) > 0 && blockStrategy == "cover_early" {
		if _, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Where("tenant_id=? AND id IN(?)", tenantId, activeIds).Data(do.JobExecution{Status: jobmodel.ExecutionStatusCancelling, CancelRequestedAt: gtime.Now()}).Update(); err != nil {
			return nil, err
		}
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Where("tenant_id=? AND execution_id IN(?)", tenantId, activeIds).WhereIn("status", []string{"dispatching", "running"}).Data(do.JobExecutionAttempt{Status: jobmodel.ExecutionStatusCancelling}).Update(); err != nil {
			return nil, err
		}
		if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Where("tenant_id=? AND execution_id IN(?)", tenantId, activeIds).
			WhereIn("status", []string{jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning}).Data(do.JobExecutionShard{
			Status: jobmodel.ExecutionStatusCancelling, ErrorMessage: coveredByLaterExecutionReason,
		}).Update(); err != nil {
			return nil, err
		}
		s.notifyAgents(ctx, commandTopic(tenantId))
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Where("tenant_id=? AND execution_id IN(?)", tenantId, activeIds).Where("status", jobmodel.ExecutionStatusQueued).Data(do.JobExecutionAttempt{
			Status: jobmodel.ExecutionStatusCancelled, FinishedAt: gtime.Now(), ErrorMessage: coveredByLaterExecutionReason,
		}).Update(); err != nil {
			return nil, err
		}
		if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Where("tenant_id=? AND execution_id IN(?)", tenantId, activeIds).
			Where("status", jobmodel.ExecutionStatusQueued).Data(do.JobExecutionShard{
			Status: jobmodel.ExecutionStatusCancelled, FinishedAt: gtime.Now(), ErrorMessage: coveredByLaterExecutionReason,
		}).Update(); err != nil {
			return nil, err
		}
		for _, activeID := range activeIds {
			if _, _, err := s.finalizeTerminalExecution(ctx, tx, tenantId, activeID, coveredByLaterExecutionReason, time.Now().UTC()); err != nil {
				return nil, err
			}
		}
	}
	output.ExecutionId = snowflake.GenID()
	now := gtime.Now()
	snapshot := definitionSnapshot(job, effectiveRouteStrategy(job.RouteStrategy, configuration.RouteStrategy))
	encryptedTriggerParams, err := envelope.EncryptJSONObject(ctx, tenantId, job.Id, PurposeTriggerParams, normalizedJSONObject(params))
	if err != nil {
		return nil, err
	}
	data := do.JobExecution{
		Id: output.ExecutionId, TenantId: tenantId, JobId: job.Id, RuntimeEnvironmentId: job.RuntimeEnvironmentId,
		JobCode: job.Code, JobName: job.Name, TriggerType: triggerType,
		TriggerKey: triggerKey, Status: executionStatus, DefinitionSnapshot: gjson.New(snapshot), TriggerParams: gjson.New(encryptedTriggerParams),
		Result: gjson.New(map[string]any{}), TotalShards: totalShards, TriggeredAt: now, RequestedBy: requestedBy,
		ScriptDependentsAllowed: scriptDependentsAllowed,
		TraceId:                 traceIdFromContext(ctx),
	}
	if parentExecutionId > 0 {
		data.ParentExecutionId = parentExecutionId
	}
	if scheduledAt != nil {
		data.ScheduledAt = gtime.NewFromTime(*scheduledAt)
	}
	if executionStatus == jobmodel.ExecutionStatusSkipped {
		data.Status = jobmodel.ExecutionStatusQueued
		data.ErrorMessage = discardLaterReason
	}
	if _, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Data(data).Insert(); err != nil {
		return nil, err
	}
	if scheduledAt != nil {
		observability.ObserveJobCreation(time.Since(*scheduledAt))
	}
	if executionStatus == jobmodel.ExecutionStatusSkipped {
		shardID, attemptID := snowflake.GenID(), snowflake.GenID()
		if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Data(do.JobExecutionShard{
			Id: shardID, TenantId: tenantId, ExecutionId: output.ExecutionId, ShardIndex: 0, ShardTotal: 1,
			ShardParam: gjson.New(map[string]any{"index": 0, "total": 1}), Status: jobmodel.ExecutionStatusSkipped,
			CurrentAttempt: 1, Result: gjson.New(map[string]any{}), ErrorMessage: data.ErrorMessage, FinishedAt: now,
		}).Insert(); err != nil {
			return nil, err
		}
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Data(do.JobExecutionAttempt{
			Id: attemptID, TenantId: tenantId, ExecutionId: output.ExecutionId, ShardId: shardID, AttemptNo: 1,
			Status: jobmodel.ExecutionStatusSkipped, AvailableAt: now, LeaseToken: 0, Retryable: false,
			Result: gjson.New(map[string]any{}), ErrorMessage: data.ErrorMessage, FinishedAt: now,
		}).Insert(); err != nil {
			return nil, err
		}
		if _, _, err := s.finalizeTerminalExecution(ctx, tx, tenantId, output.ExecutionId, discardLaterReason, now.Time); err != nil {
			return nil, err
		}
		return output, nil
	}
	if err = insertQueuedShardsTx(ctx, tx, tenantId, output.ExecutionId, totalShards, preferredAgents, now); err != nil {
		return nil, err
	}
	s.notifyAgents(ctx, assignmentTopic(tenantId, job.RuntimeEnvironmentId))
	_, err = tx.Model(dao.JobDefinition.Table()).Ctx(ctx).Where(do.JobDefinition{Id: job.Id, TenantId: tenantId}).Data(do.JobDefinition{LastTriggeredAt: now}).Update()
	if err != nil {
		return nil, err
	}
	return output, nil
}

// insertQueuedShardsTx 按批写入新执行的分片和首个尝试，每个分片一行分片、一行尝试。
func insertQueuedShardsTx(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	executionId int64,
	totalShards int,
	preferredAgents []int64,
	now *gtime.Time,
) error {
	shards := make([]do.JobExecutionShard, 0, totalShards)
	attempts := make([]do.JobExecutionAttempt, 0, totalShards)
	for shardIndex := 0; shardIndex < totalShards; shardIndex++ {
		shardId := snowflake.GenID()
		preferredAgentId := int64(0)
		if len(preferredAgents) > 0 {
			preferredAgentId = preferredAgents[shardIndex%len(preferredAgents)]
		}
		shards = append(shards, do.JobExecutionShard{
			Id: shardId, TenantId: tenantId, ExecutionId: executionId, ShardIndex: shardIndex, ShardTotal: totalShards,
			ShardParam: gjson.New(map[string]any{"index": shardIndex, "total": totalShards}), PreferredAgentId: preferredAgentId,
			Status: jobmodel.ExecutionStatusQueued, CurrentAttempt: 1,
		})
		attempts = append(attempts, do.JobExecutionAttempt{
			Id: snowflake.GenID(), TenantId: tenantId, ExecutionId: executionId, ShardId: shardId, AttemptNo: 1,
			Status: jobmodel.ExecutionStatusQueued, AvailableAt: now, LeaseToken: 0, Retryable: true, Result: gjson.New(map[string]any{}),
		})
	}
	if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Data(shards).Batch(executionInsertBatchSize).Insert(); err != nil {
		return err
	}
	_, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Data(attempts).Batch(executionInsertBatchSize).Insert()
	return err
}

func (s *Service) routeAgents(ctx context.Context, tx gdb.TX, tenantId string, job entity.JobDefinition, configuration entity.AgentConfiguration, shardCount int, hashKey string) ([]int64, string, error) {
	route := effectiveRouteStrategy(job.RouteStrategy, configuration.RouteStrategy)
	var rows []struct {
		Id                   int64       `json:"id"`
		TotalSlots           int         `json:"total_slots"`
		AvailableSlots       int         `json:"available_slots"`
		Running              int         `json:"running"`
		DispatchCount        int64       `json:"dispatch_count"`
		LastAssignedAt       *gtime.Time `json:"last_assigned_at"`
		LastPreferredShardId int64       `json:"last_preferred_shard_id"`
	}
	selector := "{}"
	if job.AgentSelector != nil {
		selector = job.AgentSelector.String()
	}
	// 只算能跑这个脚本（脚本和参数都对得上）的节点：分片广播按节点数切分片，没有脚本的节点也算进去的话，
	// 它分到的分片会被别的节点接走，同一台机器跑两遍。
	scriptCondition, scriptArgs := scriptAgentCondition("a", job.HandlerType, job.HandlerParams)
	err := tx.Model(dao.AgentNode.Table()).Ctx(ctx).As("a").Fields(routeAgentFields(route)).
		Where(do.AgentNode{TenantId: tenantId, RuntimeEnvironmentId: job.RuntimeEnvironmentId, AgentType: "task", Status: "online"}).
		Where("a.deleted_at IS NULL").
		Where("a.capabilities @> jsonb_build_array(CAST(? AS text))", job.HandlerType).
		Where(scriptCondition, scriptArgs...).
		Where("a.labels @> ?::jsonb", selector).
		Order("a.id ASC").Scan(&rows)
	if err != nil {
		return nil, route, err
	}
	candidates := make([]AgentCandidate, 0, len(rows))
	var lastPreferredAgentID, lastPreferredShardID int64
	for _, row := range rows {
		if row.LastPreferredShardId > lastPreferredShardID {
			lastPreferredAgentID, lastPreferredShardID = row.Id, row.LastPreferredShardId
		}
		if routeAgentEligibleForPlanning(route, row.AvailableSlots) {
			candidates = append(candidates, AgentCandidate{ID: row.Id, Online: true, Capacity: row.TotalSlots, AvailableSlots: row.AvailableSlots, Running: row.Running, DispatchCount: row.DispatchCount, LastAssignedAt: row.LastAssignedAt})
		}
	}
	var dispatchCursor uint64
	if route == "round_robin" {
		dispatchCursor = roundRobinCursor(candidates, lastPreferredAgentID)
	}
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

// routeAgentFields 是路由查候选节点时取的列。在跑数（busyover）、累计派发数（lfu）、最近一次派发时间（lru）、最近一次被选作
// 首选节点的分片（round_robin）只有用到它的策略才查，其余给 0 或空：累计派发数和最近派发时间要把节点全部的历史尝试数一遍，
// 默认的轮询不付这个代价。
func routeAgentFields(route string) string {
	running, dispatchCount, lastAssignedAt, lastPreferredShard := "0", "0", "NULL::timestamptz", "0"
	switch route {
	case "busyover":
		running = "(SELECT COUNT(*) FROM job_execution_attempt x WHERE x.tenant_id=a.tenant_id AND x.agent_id=a.id AND x.status IN ('dispatching','running','cancelling'))"
	case "lfu":
		dispatchCount = "(SELECT COUNT(*) FROM job_execution_attempt x WHERE x.tenant_id=a.tenant_id AND x.agent_id=a.id)"
	case "lru":
		lastAssignedAt = "(SELECT MAX(x.dispatched_at) FROM job_execution_attempt x WHERE x.tenant_id=a.tenant_id AND x.agent_id=a.id)"
	case "round_robin":
		// 走 idx_job_execution_shard_preferred (tenant_id, preferred_agent_id, id)，每个节点只读一条索引。
		lastPreferredShard = "COALESCE((SELECT MAX(s.id) FROM job_execution_shard s WHERE s.tenant_id=a.tenant_id AND s.preferred_agent_id=a.id),0)"
	}
	return "a.id,a.total_slots,a.available_slots," + running + " AS running," + dispatchCount + " AS dispatch_count," +
		lastAssignedAt + " AS last_assigned_at," + lastPreferredShard + " AS last_preferred_shard_id"
}

// roundRobinCursor 是轮询的起点：上一个分片的首选节点（lastAgentID，在这批候选里编号最大的分片所指的节点）之后、按 ID
// 排第一个的候选节点；没有分片选过这批节点时从第一个开始。同一次执行的多个分片从起点依次往后取。
// 原来的游标是这个环境累计的分片数，每次派发都要把环境的全部历史分片数一遍（100 万个执行约 300～700 毫秒）；
// 候选节点不变时两者轮到的顺序相同，节点增减时从上一个用过的节点接着往后轮。
func roundRobinCursor(candidates []AgentCandidate, lastAgentID int64) uint64 {
	cursor := 0
	for cursor < len(candidates) && candidates[cursor].ID <= lastAgentID {
		cursor++
	}
	return uint64(cursor)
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

// triggerOriginAllowsScripts 判断这次触发的来源能否经依赖链带起脚本或命令类子任务，结果记在执行的
// script_dependents_allowed 上并沿依赖链向下传：
//   - 调度触发：调度由任务编辑人配置，设置或改动带脚本后代的任务的调度需要脚本任务权限（见 ensureScriptDescendantPermissionTx）；
//   - 手动触发、手动重试：操作人当前有脚本任务权限；
//   - 开放接口：公开接口没有调用方身份，Token 的授权只针对绑定的那个任务，一律不带起脚本或命令类子任务；
//   - 依赖触发：沿用父执行的结果。
func (s *Service) triggerOriginAllowsScripts(ctx context.Context, tx gdb.TX, tenantID, triggerType string, requestedBy, parentExecutionID int64) (bool, error) {
	switch triggerType {
	case jobmodel.ScheduleTypeCron, jobmodel.ScheduleTypeFixedInterval, jobmodel.ScheduleTypeFixedDelay:
		return true, nil
	case "manual", "retry":
		if requestedBy <= 0 {
			return false, nil
		}
		return systemaccess.HasAnyAccessCode(ctx, requestedBy, []string{"job-center:job:script"})
	case "parent":
		if parentExecutionID <= 0 {
			return false, nil
		}
		value, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Fields("script_dependents_allowed").
			Where(do.JobExecution{Id: parentExecutionID, TenantId: tenantID}).Value()
		if err != nil {
			return false, err
		}
		return value.Bool(), nil
	default:
		return false, nil
	}
}
