package jobcenter

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/observability"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
)

func (s *Service) claimAgentAssignments(ctx context.Context, tx gdb.TX, identity jobmodel.AgentIdentity, capabilities []string, limit int) ([]jobmodel.AgentAssignment, error) {
	if len(capabilities) == 0 || limit <= 0 {
		return []jobmodel.AgentAssignment{}, nil
	}
	var agent entity.AgentNode
	if err := tx.Model(dao.AgentNode.Table()).Ctx(ctx).
		Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId, Status: "online"}).
		LockUpdate().Scan(&agent); err != nil {
		if isNoAssignmentError(err) {
			return []jobmodel.AgentAssignment{}, nil
		}
		return nil, err
	}
	if agent.Id == 0 {
		return []jobmodel.AgentAssignment{}, nil
	}
	capabilities = intersectCapabilities(capabilities, jsonStringArray(agent.Capabilities))
	if len(capabilities) == 0 {
		return []jobmodel.AgentAssignment{}, nil
	}
	if limit > agent.AvailableSlots {
		limit = agent.AvailableSlots
	}
	if limit <= 0 {
		return []jobmodel.AgentAssignment{}, nil
	}
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprintf("%s:job-environment:%d", identity.TenantId, identity.RuntimeEnvironmentId)); err != nil {
		return nil, err
	}
	var configuration entity.AgentConfiguration
	if err := tx.Model(dao.AgentConfiguration.Table()).Ctx(ctx).
		Where(do.AgentConfiguration{TenantId: identity.TenantId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId, AgentType: agentmodel.AgentTypeTask, Status: jobmodel.StatusEnabled}).
		LockUpdate().Scan(&configuration); err != nil {
		if isNoAssignmentError(err) {
			return []jobmodel.AgentAssignment{}, nil
		}
		return nil, err
	}
	if configuration.Id == 0 {
		return []jobmodel.AgentAssignment{}, nil
	}
	type candidate struct {
		AvailableAt *gtime.Time `json:"available_at"`
		Id          int64       `json:"id"`
	}
	activeStatuses := []string{jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}
	agentLabels := "{}"
	if agent.Labels != nil {
		agentLabels = agent.Labels.String()
	}
	assignments := make([]jobmodel.AgentAssignment, 0, limit)
	// 与排队超时共用“能否认领”的定义（agentCanClaimCondition），上面的配置与能力检查只是提前返回。
	claimable, claimableArgs := agentCanClaimCondition(s.agentOnlineSince(time.Now()))
	for claimIndex := 0; claimIndex < limit; claimIndex++ {
		var candidate candidate
		if err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).As("a").Fields("a.id,a.available_at").
			InnerJoin(dao.JobExecutionShard.Table()+" s", "s.id=a.shard_id AND s.tenant_id=a.tenant_id").
			InnerJoin(dao.JobExecution.Table()+" e", "e.id=a.execution_id AND e.tenant_id=a.tenant_id").
			Where("EXISTS (SELECT 1 FROM agent_node n WHERE n.id=? AND "+claimable+")", append([]any{identity.AgentRecordId}, claimableArgs...)...).
			Where("a.tenant_id", identity.TenantId).Where("a.status", jobmodel.ExecutionStatusQueued).
			// 先按 (tenant_id, status, available_at) 索引取出本租户可领取的排队尝试（受租户在途分片配额限制，最多约 1 万条），
			// 再逐条按主键连分片、执行核对。条件与上一行和下面的 available_at 相同，只是让规划器从排队尝试出发：
			// 执行快照上的 jsonb 条件估算行数极小，不这样写时规划器会全表扫执行表（全部历史）再连回尝试。
			Where("a.id = ANY(ARRAY(SELECT q.id FROM job_execution_attempt q WHERE q.tenant_id=? AND q.status=? AND q.available_at<=NOW()))",
				identity.TenantId, jobmodel.ExecutionStatusQueued).
			Where("e.cancel_requested_at IS NULL").
			Where("a.available_at<=NOW()").Where("e.runtime_environment_id", identity.RuntimeEnvironmentId).
			WhereIn("e.definition_snapshot->>'handlerType'", capabilities).
			Where("?::jsonb @> COALESCE(e.definition_snapshot->'agentSelector','{}'::jsonb)", agentLabels).
			// 首选节点只在可领取后的 preferredAgentClaimWindow 内独占，之后任何符合条件的节点都能认领。
			Where(`(COALESCE(s.preferred_agent_id,0) IN (0,?) OR a.available_at <= NOW()-(?*INTERVAL '1 second') OR NOT EXISTS (
				SELECT 1 FROM agent_node pa WHERE pa.id=s.preferred_agent_id AND pa.tenant_id=s.tenant_id
				AND pa.status='online' AND pa.available_slots>0 AND pa.deleted_at IS NULL
				AND pa.capabilities @> jsonb_build_array(e.definition_snapshot->>'handlerType')
				AND pa.labels @> COALESCE(e.definition_snapshot->'agentSelector','{}'::jsonb)
				AND `+nodeHasScriptCondition("pa")+`))`,
				identity.AgentRecordId, int(preferredAgentClaimWindow/time.Second)).
			// 环境并发上限：租户和环境已由上面的条件固定为本 Agent 的，这里直接用参数，整条语句只算一次；
			// 写成按 a、e 关联的子查询时每条候选尝试都要重数一遍，环境满载时每次拉取都把排队尝试逐条数完。
			Where(`(SELECT COUNT(*) FROM job_execution_attempt ga
				JOIN job_execution ge ON ge.id=ga.execution_id AND ge.tenant_id=ga.tenant_id
				WHERE ga.tenant_id=? AND ge.runtime_environment_id=?
				AND ga.status IN(?)) <
				(SELECT max_concurrency FROM agent_configuration gg
				 WHERE gg.runtime_environment_id=? AND gg.tenant_id=?
				 AND gg.agent_type='task' AND gg.status='enabled' AND gg.deleted_at IS NULL)`,
				identity.TenantId, identity.RuntimeEnvironmentId, activeStatuses, identity.RuntimeEnvironmentId, identity.TenantId).
			Where(`(SELECT COUNT(*) FROM job_execution_attempt ja
				JOIN job_execution je ON je.id=ja.execution_id AND je.tenant_id=ja.tenant_id
				WHERE ja.tenant_id=a.tenant_id AND je.job_id=e.job_id
				AND ja.status IN(?)) <
				COALESCE(NULLIF(e.definition_snapshot->>'maxConcurrency','')::integer,1)`, activeStatuses).
			Order("a.available_at ASC,a.id ASC").Limit(1).LockUpdate().Scan(&candidate); err != nil {
			if isNoAssignmentError(err) {
				break
			}
			return nil, err
		}
		if candidate.Id == 0 {
			break
		}
		prepared, err := s.prepareAssignmentTx(ctx, tx, identity.TenantId, candidate.Id)
		if err != nil {
			return nil, err
		}
		if prepared.unavailable {
			// 快照记的加密参数在当前任务配置里取不到（任务已删除，或加密参数已被删掉、改名）：这次尝试失败，不发给 Agent。
			if err = s.terminateQueuedAttemptsTx(ctx, tx, identity.TenantId, []queuedAttemptRef{prepared.ref},
				jobmodel.ExecutionStatusFailed, secretParamsUnavailableReason, time.Now().UTC()); err != nil {
				return nil, err
			}
			continue
		}
		now := time.Now().UTC()
		expiresAt := now.Add(time.Duration(s.runtimeConfig().LeaseSeconds) * time.Second)
		result, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
			Where(do.JobExecutionAttempt{Id: candidate.Id, TenantId: identity.TenantId, Status: jobmodel.ExecutionStatusQueued}).
			Data(do.JobExecutionAttempt{Status: jobmodel.ExecutionStatusDispatching, AgentId: identity.AgentRecordId,
				LeaseToken: gdb.Raw("lease_token + 1"), LeaseExpiresAt: gtime.New(expiresAt), DispatchedAt: gtime.New(now),
				AgentVersion: agent.Version, ScriptDigest: nodeScriptDigest(agent.Scripts, prepared.handlerType, prepared.script)}).Update()
		if err != nil {
			return nil, err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			continue
		}
		type assignmentRow struct {
			AttemptId      int64       `json:"attempt_id"`
			AttemptNo      int         `json:"attempt_no"`
			LeaseToken     int64       `json:"lease_token"`
			LeaseExpiresAt *gtime.Time `json:"lease_expires_at"`
			ExecutionId    int64       `json:"execution_id"`
			JobId          int64       `json:"job_id"`
			ShardId        int64       `json:"shard_id"`
			ShardIndex     int         `json:"shard_index"`
			ShardTotal     int         `json:"shard_total"`
			TriggerKey     string      `json:"trigger_key"`
		}
		var row assignmentRow
		if err = tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).As("a").
			Fields(`a.id AS attempt_id,a.attempt_no,a.lease_token,a.lease_expires_at,
				e.id AS execution_id,e.job_id,e.trigger_key,
				s.id AS shard_id,s.shard_index,s.shard_total`).
			InnerJoin(dao.JobExecutionShard.Table()+" s", "s.id=a.shard_id AND s.tenant_id=a.tenant_id").
			InnerJoin(dao.JobExecution.Table()+" e", "e.id=a.execution_id AND e.tenant_id=a.tenant_id").
			Where("a.id", candidate.Id).Where("a.tenant_id", identity.TenantId).Scan(&row); err != nil {
			return nil, err
		}
		timeoutSeconds := prepared.timeoutSeconds
		leaseExpiresAt := ""
		if row.LeaseExpiresAt != nil {
			leaseExpiresAt = row.LeaseExpiresAt.Time.UTC().Format(time.RFC3339Nano)
		}
		deadlineAt := ""
		if timeoutSeconds > 0 {
			deadlineAt = now.Add(time.Duration(timeoutSeconds) * time.Second).Format(time.RFC3339Nano)
		}
		if _, err = tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).
			Where(do.JobExecutionShard{Id: row.ShardId, TenantId: identity.TenantId}).
			Data(do.JobExecutionShard{Status: jobmodel.ExecutionStatusDispatching, AssignedAgentId: identity.AgentRecordId}).Update(); err != nil {
			return nil, err
		}
		if _, err = tx.Model(dao.JobExecution.Table()).Ctx(ctx).
			Where(do.JobExecution{Id: row.ExecutionId, TenantId: identity.TenantId, Status: jobmodel.ExecutionStatusQueued}).
			Data(do.JobExecution{Status: jobmodel.ExecutionStatusDispatching}).Update(); err != nil {
			return nil, err
		}
		if candidate.AvailableAt != nil {
			observability.ObserveJobClaimWait(now.Sub(candidate.AvailableAt.Time))
		}
		assignments = append(assignments, jobmodel.AgentAssignment{
			ExecutionId: row.ExecutionId, JobId: row.JobId, ShardId: row.ShardId, AttemptId: row.AttemptId,
			AttemptNo: row.AttemptNo, LeaseToken: row.LeaseToken, LeaseExpiresAt: leaseExpiresAt,
			HandlerName: prepared.handlerType, Payload: prepared.payload, TimeoutSeconds: timeoutSeconds, DeadlineAt: deadlineAt,
			IdempotencyKey: fmt.Sprintf("%s:%d:%d", row.TriggerKey, row.ShardIndex, row.AttemptNo),
			ShardIndex:     row.ShardIndex, ShardTotal: row.ShardTotal,
		})
	}
	if len(assignments) > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE agent_node SET available_slots=GREATEST(available_slots-$1,0),updated_at=NOW()
			WHERE tenant_id=$2 AND id=$3`, len(assignments), identity.TenantId, identity.AgentRecordId); err != nil {
			return nil, err
		}
	}
	return assignments, nil
}

func validateAgentRequest(identity jobmodel.AgentIdentity, agentID, environment string) error {
	if identity.TenantId == "" || identity.AgentRecordId <= 0 || identity.AgentId == "" || identity.RuntimeEnvironmentId <= 0 {
		return credentialError("job.agent_identity_invalid")
	}
	if strings.TrimSpace(agentID) != identity.AgentId {
		return credentialError("job.agent_id_mismatch")
	}
	if strings.TrimSpace(environment) != "" && strings.TrimSpace(environment) != identity.EnvironmentCode {
		return credentialError("job.environment_credential_mismatch")
	}
	return nil
}

func normalizeCapabilities(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.ToLower(strings.TrimSpace(item))
		if _, ok := supportedHandlers[item]; !ok {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	return result
}

func intersectCapabilities(requested, registered []string) []string {
	registeredSet := make(map[string]struct{}, len(registered))
	for _, capability := range normalizeCapabilities(registered) {
		registeredSet[capability] = struct{}{}
	}
	result := make([]string, 0, len(requested))
	for _, capability := range normalizeCapabilities(requested) {
		if _, ok := registeredSet[capability]; ok {
			result = append(result, capability)
		}
	}
	return result
}

// reconcileAgentDrainState 用心跳合并节点状态。管理员要求的排空一直保持；管理员刚恢复（状态置为离线）
// 而 Agent 还在排空时保持离线，继续下发恢复命令；Agent 自己报的排空（停机时）只反映当前进程。
func reconcileAgentDrainState(storedStatus string, drainRequested, reportedDraining bool) string {
	switch {
	case drainRequested:
		return "draining"
	case storedStatus == "offline" && reportedDraining:
		return "offline"
	case reportedDraining:
		return "draining"
	default:
		return "online"
	}
}

func countAgentActiveAttempts(ctx context.Context, tx gdb.TX, tenantID string, agentID int64) (int, error) {
	return tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{TenantId: tenantID, AgentId: agentID}).
		WhereIn("status", []string{
			jobmodel.ExecutionStatusDispatching,
			jobmodel.ExecutionStatusRunning,
			jobmodel.ExecutionStatusCancelling,
		}).Count()
}

func effectiveAgentAvailableSlots(total, reported, active int) int {
	if total < 0 {
		total = 0
	}
	if reported < 0 {
		reported = 0
	}
	if reported > total {
		reported = total
	}
	capacity := total - active
	if capacity < 0 {
		capacity = 0
	}
	if reported < capacity {
		return reported
	}
	return capacity
}

func isNoAssignmentError(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

func protocolTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

func protocolTimeWithinDeviation(agentTime, serverTime time.Time, maxDeviation time.Duration) bool {
	delta := agentTime.Sub(serverTime)
	return delta >= -maxDeviation && delta <= maxDeviation
}

// preparedAssignment 是认领前准备好的启动命令。
type preparedAssignment struct {
	ref            queuedAttemptRef
	handlerType    string
	script         string
	payload        json.RawMessage
	timeoutSeconds int
	// unavailable 表示快照记的加密参数在当前任务配置里取不到，这次尝试要失败。
	unavailable bool
}

// prepareAssignmentTx 按执行快照和当前任务配置的加密参数准备一次尝试的启动命令。
func (s *Service) prepareAssignmentTx(ctx context.Context, tx gdb.TX, tenantID string, attemptID int64) (preparedAssignment, error) {
	var row struct {
		Id          int64       `json:"id"`
		ExecutionId int64       `json:"execution_id"`
		ShardId     int64       `json:"shard_id"`
		JobId       int64       `json:"job_id"`
		Definition  *gjson.Json `json:"definition_snapshot"`
	}
	if err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).As("a").
		Fields("a.id,a.execution_id,a.shard_id,e.job_id,e.definition_snapshot").
		InnerJoin(dao.JobExecution.Table()+" e", "e.id=a.execution_id AND e.tenant_id=a.tenant_id").
		Where("a.id", attemptID).Where("a.tenant_id", tenantID).Scan(&row); err != nil {
		return preparedAssignment{}, err
	}
	prepared := preparedAssignment{ref: queuedAttemptRef{Id: row.Id, ExecutionId: row.ExecutionId, ShardId: row.ShardId}}
	snapshot := map[string]any{}
	if row.Definition != nil {
		prepared.handlerType = row.Definition.Get("handlerType", "").String()
		prepared.timeoutSeconds = row.Definition.Get("timeoutSeconds", 0).Int()
		snapshot = row.Definition.Get("handlerParams", map[string]any{}).Map()
	}
	if script, ok := snapshot["script"].(string); ok {
		prepared.script = script
	}
	secrets := map[string]string{}
	if _, names := splitStoredHandlerParams(prepared.handlerType, snapshot); len(names) > 0 {
		var job entity.JobDefinition
		if err := optionalScanError(tx.Model(dao.JobDefinition.Table()).Ctx(ctx).Fields("id,secret_params").
			Where(do.JobDefinition{Id: row.JobId, TenantId: tenantID}).Scan(&job)); err != nil {
			return preparedAssignment{}, err
		}
		if job.Id > 0 {
			values, err := decryptJobSecrets(ctx, tenantID, job.Id, job.SecretParams)
			if err != nil && !payloadUndecryptable(err) {
				return preparedAssignment{}, err
			}
			secrets = values
		}
	}
	payload, err := assignmentPayload(prepared.handlerType, snapshot, secrets)
	if errors.Is(err, errSecretParamsUnavailable) {
		prepared.unavailable = true
		return prepared, nil
	}
	if err != nil {
		return preparedAssignment{}, err
	}
	prepared.payload = payload
	return prepared, nil
}

func attemptIdentityMatches(attempt entity.JobExecutionAttempt, identity jobmodel.AgentIdentity, executionID, shardID, leaseToken int64) bool {
	return attempt.Id > 0 && attempt.TenantId == identity.TenantId && attempt.ExecutionId == executionID &&
		attempt.ShardId == shardID && attempt.AgentId == identity.AgentRecordId && LeaseTokenMatches(attempt.LeaseToken, leaseToken)
}

func canAppendAttemptLog(attempt entity.JobExecutionAttempt, now time.Time, terminalGrace time.Duration) bool {
	if isExecutionTerminalStatus(attempt.Status) {
		return terminalGrace > 0 && attempt.FinishedAt != nil && !now.After(attempt.FinishedAt.Time.Add(terminalGrace))
	}
	return (attempt.Status == jobmodel.ExecutionStatusRunning || attempt.Status == jobmodel.ExecutionStatusCancelling) &&
		attempt.LeaseExpiresAt != nil && attempt.LeaseExpiresAt.Time.After(now)
}

func isAgentTerminalStatus(status string) bool {
	return status == jobmodel.ExecutionStatusSucceeded || status == jobmodel.ExecutionStatusFailed ||
		status == jobmodel.ExecutionStatusTimedOut || status == jobmodel.ExecutionStatusCancelled
}
