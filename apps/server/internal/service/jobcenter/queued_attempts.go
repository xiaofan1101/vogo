package jobcenter

import (
	"context"
	"sort"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
)

const (
	// queuedAttemptExpiredReason、secretParamsUnavailableReason 是写进 error_message 的原因编码（见 scheduler.go 的说明）。
	queuedAttemptExpiredReason    = "job.reason_queued_attempt_expired"
	secretParamsUnavailableReason = "job.reason_secret_params_unavailable"
)

type queuedAttemptRef struct {
	Id          int64 `json:"id"`
	ExecutionId int64 `json:"execution_id"`
	ShardId     int64 `json:"shard_id"`
}

// agentCanClaimCondition 是“agent_node n 现在能认领执行 e 的排队尝试”的唯一定义，排队超时和 Agent 认领共用：
// n 是 e 所在环境的 Task Agent，在线（状态 online 且最近一次心跳在 HeartbeatTimeoutSecond 内，即 onlineSince 之后），
// 能力包含任务类型、标签满足 agentSelector，python、go 任务还要求 n 报过这个内置脚本（nodeHasScriptCondition）；
// 该环境有启用的 task 类 agent_configuration。并发上限、串行策略和空闲槽位只决定何时认领，不属于这里的“能否认领”。
func agentCanClaimCondition(onlineSince time.Time) (string, []any) {
	return `n.tenant_id=e.tenant_id AND n.runtime_environment_id=e.runtime_environment_id
		AND n.agent_type='task' AND n.status='online' AND n.last_seen_at >= ? AND n.deleted_at IS NULL
		AND n.capabilities @> jsonb_build_array(e.definition_snapshot->>'handlerType')
		AND n.labels @> COALESCE(e.definition_snapshot->'agentSelector','{}'::jsonb)
		AND ` + nodeHasScriptCondition("n") + `
		AND EXISTS (SELECT 1 FROM agent_configuration c
			WHERE c.tenant_id=e.tenant_id AND c.runtime_environment_id=e.runtime_environment_id
			AND c.agent_type='task' AND c.status='enabled' AND c.deleted_at IS NULL)`,
		[]any{onlineSince}
}

// nodeHasScriptCondition 是“节点 alias 能运行执行 e 的脚本”：http 任务不需要脚本；python、go 任务要求节点注册时报的
// 内置脚本清单里有同类型、同名的脚本，而且参数对得上：任务填的参数（含加密参数）节点的脚本都声明了，节点的脚本要求必填的
// 任务都填了。滚动升级时新旧版本 Agent 上同名脚本的参数可能不同，只比名字会把任务派给参数对不上的旧 Agent，执行直接失败；
// 对不上的 Agent 不认领，没有能认领的 Agent 时按排队过期处理（expireStaleQueuedAttemptsTx）。
// jsonb 的「?」运算符会被当成占位符，这里用 jsonb_exists。
func nodeHasScriptCondition(alias string) string {
	return scriptMatchCondition(alias, "e.definition_snapshot->>'handlerType'", "e.definition_snapshot->'handlerParams'")
}

// scriptAgentCondition 是同一个条件，任务类型和脚本配置用参数传入（挑选执行节点时还没有执行记录可引用）。
func scriptAgentCondition(alias, handlerType string, handlerParams *gjson.Json) (string, []any) {
	params := "{}"
	if handlerParams != nil && !handlerParams.IsNil() {
		params = handlerParams.MustToJsonString()
	}
	return "EXISTS (SELECT 1 FROM (SELECT ?::text AS handler_type, ?::jsonb AS handler_params) job WHERE " +
		scriptMatchCondition(alias, "job.handler_type", "job.handler_params") + ")", []any{handlerType, params}
}

func scriptMatchCondition(alias, handlerType, handlerParams string) string {
	return `(` + handlerType + ` NOT IN ('python','go') OR (` + alias + `.scripts @> jsonb_build_array(jsonb_build_object(
			'type', ` + handlerType + `, 'name', ` + handlerParams + `->>'script'))
		AND EXISTS (SELECT 1 FROM jsonb_array_elements(` + alias + `.scripts) script
			WHERE script->>'type' = ` + handlerType + ` AND script->>'name' = ` + handlerParams + `->>'script'
			AND NOT EXISTS (SELECT 1 FROM (
					SELECT jsonb_object_keys(COALESCE(` + handlerParams + `->'params', '{}'::jsonb)) AS name
					UNION SELECT jsonb_array_elements_text(COALESCE(` + handlerParams + `->'secretParams', '[]'::jsonb))
				) given
				WHERE NOT EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(script->'params', '[]'::jsonb)) declared WHERE declared->>'name' = given.name))
			AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(script->'params', '[]'::jsonb)) declared
				WHERE COALESCE((declared->>'required')::boolean, false)
				AND NOT jsonb_exists(COALESCE(` + handlerParams + `->'params', '{}'::jsonb), declared->>'name')
				AND NOT jsonb_exists(COALESCE(` + handlerParams + `->'secretParams', '[]'::jsonb), declared->>'name')))))`
}

// agentOnlineSince 返回按心跳判定在线的最早心跳时间。
func (s *Service) agentOnlineSince(now time.Time) time.Time {
	return now.Add(-time.Duration(s.runtimeConfig().HeartbeatTimeoutSecond) * time.Second)
}

// expireStaleQueuedAttemptsTx 把可领取后超过 queuedAttemptExpiry、且当前没有 Agent 能认领（agentCanClaimCondition）的尝试按失败结束，
// 使离线、缺少匹配 Agent 或环境 Task Agent 配置已停用的执行进入终态，不再永久占用租户配额，并能被保留期清理回收。
// 有能认领的 Agent 时，排队只是被串行策略或并发上限挡住，继续等待而不判失败。
func (s *Service) expireStaleQueuedAttemptsTx(ctx context.Context, tx gdb.TX, tenantID string, now time.Time) error {
	config := s.runtimeConfig()
	claimable, claimableArgs := agentCanClaimCondition(s.agentOnlineSince(now))
	var attempts []queuedAttemptRef
	if err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).As("a").Fields("a.id,a.execution_id,a.shard_id").
		InnerJoin(dao.JobExecution.Table()+" e", "e.id=a.execution_id AND e.tenant_id=a.tenant_id").
		Where("a.tenant_id", tenantID).Where("a.status", jobmodel.ExecutionStatusQueued).
		Where("a.available_at < ?", now.Add(-queuedAttemptExpiry)).
		Where("NOT EXISTS (SELECT 1 FROM agent_node n WHERE "+claimable+")", claimableArgs...).
		Order("a.available_at ASC,a.id ASC").Limit(config.SchedulerBatchSize).
		LockUpdateSkipLocked().Scan(&attempts); err != nil {
		return err
	}
	return s.terminateQueuedAttemptsTx(ctx, tx, tenantID, attempts, jobmodel.ExecutionStatusFailed, queuedAttemptExpiredReason, now)
}

// terminateQueuedAttemptsTx 把一组仍在排队的尝试及其分片结束为指定终态并记录原因，再逐个结算所属执行。
// 只更新仍处于 queued 的行，已被并发领取的尝试保持不变。
func (s *Service) terminateQueuedAttemptsTx(
	ctx context.Context,
	tx gdb.TX,
	tenantID string,
	attempts []queuedAttemptRef,
	status string,
	reason string,
	finishedAt time.Time,
) error {
	if len(attempts) == 0 {
		return nil
	}
	attemptIDs := make([]int64, 0, len(attempts))
	shardIDs := make([]int64, 0, len(attempts))
	executionIDs := make([]int64, 0, len(attempts))
	for _, attempt := range attempts {
		attemptIDs = append(attemptIDs, attempt.Id)
		shardIDs = append(shardIDs, attempt.ShardId)
		executionIDs = append(executionIDs, attempt.ExecutionId)
	}
	executionIDs = uniquePositiveIDs(executionIDs)
	sort.Slice(executionIDs, func(i, j int) bool { return executionIDs[i] < executionIDs[j] })
	finished := gtime.New(finishedAt)
	if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{TenantId: tenantID, Status: jobmodel.ExecutionStatusQueued}).WhereIn("id", attemptIDs).
		Data(do.JobExecutionAttempt{Status: status, Retryable: false, FinishedAt: finished, ErrorMessage: reason}).Update(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).
		Where(do.JobExecutionShard{TenantId: tenantID, Status: jobmodel.ExecutionStatusQueued}).WhereIn("id", uniquePositiveIDs(shardIDs)).
		Data(do.JobExecutionShard{Status: status, FinishedAt: finished, ErrorMessage: reason}).Update(); err != nil {
		return err
	}
	for _, executionID := range executionIDs {
		if _, _, err := s.finalizeTerminalExecution(ctx, tx, tenantID, executionID, reason, finishedAt); err != nil {
			return err
		}
	}
	return nil
}
