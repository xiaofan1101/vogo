package jobcenter

import (
	"vogo-agent-scriptspec"

	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/utility/snowflake"
)

const (
	agentPollInterval      = 250 * time.Millisecond
	maxAgentClockDeviation = 5 * time.Minute
)

func (s *Service) AuthenticateAgent(ctx context.Context, bearer string) (jobmodel.AgentIdentity, error) {
	var identity jobmodel.AgentIdentity
	tokenID, err := ParseCredentialID(bearer, AgentTokenPrefix)
	if err != nil {
		return identity, credentialError("job.agent_credential_invalid")
	}
	var locator struct {
		TenantId             string `json:"tenant_id"`
		RuntimeEnvironmentId int64  `json:"runtime_environment_id"`
		NodeId               int64  `json:"node_id"`
		AgentType            string `json:"agent_type"`
		Status               string `json:"status"`
	}
	if err = s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		return optionalScanError(pgmodel.PublicTX(txCtx, tx, dao.AgentIdentityLocator).
			Fields("tenant_id,runtime_environment_id,node_id,agent_type,status").
			Where(do.AgentIdentityLocator{TokenId: tokenID}).Scan(&locator))
	}); err != nil {
		return identity, err
	}
	if locator.TenantId == "" || locator.RuntimeEnvironmentId <= 0 || locator.NodeId <= 0 || locator.AgentType != "task" || locator.Status != "active" {
		return identity, credentialError("job.agent_credential_invalid")
	}
	if err = ensureActiveTenant(ctx, locator.TenantId); err != nil {
		return identity, err
	}
	err = s.withTenant(ctx, locator.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var agent entity.AgentNode
		if scanErr := optionalScanError(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: locator.NodeId, TenantId: locator.TenantId, RuntimeEnvironmentId: locator.RuntimeEnvironmentId, AgentType: locator.AgentType, TokenId: tokenID}).
			Scan(&agent)); scanErr != nil {
			return scanErr
		}
		if agent.Id == 0 || agent.Status == "pending" || agent.Status == "revoked" || agent.Status == "disabled" ||
			(agent.CredentialExpiresAt != nil && !agent.CredentialExpiresAt.After(gtime.Now())) ||
			!VerifyCredential(bearer, agent.SecretHash) {
			return credentialError("job.agent_credential_invalid")
		}
		var environment entity.AgentRuntimeEnvironment
		if scanErr := optionalScanError(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: agent.RuntimeEnvironmentId, TenantId: locator.TenantId, Status: jobmodel.StatusEnabled}).
			Scan(&environment)); scanErr != nil {
			return scanErr
		}
		if environment.Id == 0 {
			return credentialError("job.agent_environment_unavailable")
		}
		var configuration entity.AgentConfiguration
		if scanErr := optionalScanError(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{TenantId: locator.TenantId, RuntimeEnvironmentId: environment.Id, AgentType: locator.AgentType, Status: jobmodel.StatusEnabled}).
			Scan(&configuration)); scanErr != nil {
			return scanErr
		}
		if configuration.Id == 0 {
			return credentialError("job.agent_config_unavailable")
		}
		identity = jobmodel.AgentIdentity{
			TenantId: locator.TenantId, AgentRecordId: agent.Id, MachineId: agent.MachineId, AgentId: agent.AgentId,
			RuntimeEnvironmentId: environment.Id, EnvironmentCode: environment.Code, Status: agent.Status,
		}
		return nil
	})
	return identity, err
}

func (s *Service) AgentRegister(ctx context.Context, identity jobmodel.AgentIdentity, input jobmodel.AgentRegisterInput) (*jobmodel.AgentRegisterOutput, error) {
	if err := validateAgentRequest(identity, input.AgentId, input.Environment); err != nil {
		return nil, err
	}
	capabilities, err := validateAgentRegisterPayload(input)
	if err != nil {
		return nil, err
	}
	labels := input.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	config := s.runtimeConfig()
	heartbeatInterval := config.HeartbeatTimeoutSecond / 3
	if heartbeatInterval < 1 {
		heartbeatInterval = 1
	}
	output := &jobmodel.AgentRegisterOutput{
		Accepted: true, HeartbeatIntervalSeconds: heartbeatInterval, LeaseTTLSeconds: config.LeaseSeconds,
		MaxLogChunkBytes: effectiveAgentLogChunkBytes(config.LogChunkMaxBytes),
	}
	err = s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var agent entity.AgentNode
		if scanErr := optionalScanError(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId, AgentId: identity.AgentId}).
			LockUpdate().Scan(&agent)); scanErr != nil {
			return scanErr
		}
		if agent.Id == 0 || agent.Status == "pending" || agent.Status == "disabled" || agent.Status == "revoked" {
			return credentialError("job.agent_unavailable")
		}
		activeAttempts, countErr := countAgentActiveAttempts(txCtx, tx, identity.TenantId, identity.AgentRecordId)
		if countErr != nil {
			return countErr
		}
		// 刚启动的进程不在排空：只有管理员要求的排空跨 Agent 重启保留，Agent 上次停机时自己报的排空不再算数。
		status := "online"
		if agent.DrainRequested {
			status = "draining"
		}
		now := gtime.Now()
		_, updateErr := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId}).Data(do.AgentNode{
			Hostname: strings.TrimSpace(input.Hostname), Ip: strings.TrimSpace(input.Ip), Version: strings.TrimSpace(input.Version),
			Os: strings.TrimSpace(input.Os), Arch: strings.TrimSpace(input.Arch), Labels: gjson.New(labels),
			Capabilities: gjson.New(capabilities), Scripts: gjson.New(agentScripts(input.Scripts)), TotalSlots: input.TotalSlots,
			AvailableSlots: effectiveAgentAvailableSlots(input.TotalSlots, input.TotalSlots, activeAttempts),
			Status:         status, RegisteredAt: now, LastSeenAt: now,
		}).Update()
		return updateErr
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

// agentScripts 是要存的内置脚本清单；Agent 没报时存空数组，不存 null。
func agentScripts(items []scriptspec.Spec) []scriptspec.Spec {
	if items == nil {
		return []scriptspec.Spec{}
	}
	return items
}

func (s *Service) AgentHeartbeat(ctx context.Context, identity jobmodel.AgentIdentity, input jobmodel.AgentHeartbeatInput) error {
	if err := validateAgentRequest(identity, input.AgentId, input.Environment); err != nil {
		return err
	}
	if err := validateAgentHeartbeatPayload(input); err != nil {
		return err
	}
	return s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var agent entity.AgentNode
		if scanErr := optionalScanError(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId}).
			LockUpdate().Scan(&agent)); scanErr != nil {
			return scanErr
		}
		if agent.Id == 0 || agent.Status == "pending" || agent.Status == "disabled" || agent.Status == "revoked" {
			return credentialError("job.agent_unavailable")
		}
		activeAttempts, countErr := countAgentActiveAttempts(txCtx, tx, identity.TenantId, identity.AgentRecordId)
		if countErr != nil {
			return countErr
		}
		status := reconcileAgentDrainState(agent.Status, agent.DrainRequested, input.Draining)
		now := gtime.Now()
		if _, updateErr := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId}).Data(do.AgentNode{
			TotalSlots:     input.TotalSlots,
			AvailableSlots: effectiveAgentAvailableSlots(input.TotalSlots, input.AvailableSlots, activeAttempts),
			Status:         status, LastSeenAt: now,
		}).Update(); updateErr != nil {
			return updateErr
		}
		for _, running := range sortedByAttemptId(input.Running, func(item jobmodel.AgentRunningAttempt) int64 { return item.AttemptId }) {
			result, updateErr := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
				Where(do.JobExecutionAttempt{Id: running.AttemptId, TenantId: identity.TenantId, ExecutionId: running.ExecutionId,
					ShardId: running.ShardId, AgentId: identity.AgentRecordId, LeaseToken: running.LeaseToken}).
				WhereIn("status", []string{jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).
				Data(do.JobExecutionAttempt{LastHeartbeatAt: now}).Update()
			if updateErr != nil {
				return updateErr
			}
			if affected, _ := result.RowsAffected(); affected == 0 {
				return businessError("job.attempt_lease_invalid", i18n.Params{"attemptId": running.AttemptId})
			}
		}
		return nil
	})
}

func (s *Service) AgentCommands(ctx context.Context, identity jobmodel.AgentIdentity) ([]jobmodel.AgentCommand, error) {
	if err := validateAgentRequest(identity, identity.AgentId, identity.EnvironmentCode); err != nil {
		return nil, err
	}
	commands := make([]jobmodel.AgentCommand, 0)
	err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var agent entity.AgentNode
		if scanErr := optionalScanError(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId}).
			Scan(&agent)); scanErr != nil {
			return scanErr
		}
		if agent.Id == 0 || agent.Status == "disabled" || agent.Status == "revoked" {
			return credentialError("job.agent_unavailable")
		}
		var cancelling []struct {
			Id         int64 `json:"id"`
			LeaseToken int64 `json:"lease_token"`
		}
		if scanErr := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).Fields("id,lease_token").
			Where(do.JobExecutionAttempt{TenantId: identity.TenantId, AgentId: identity.AgentRecordId, Status: jobmodel.ExecutionStatusCancelling}).
			Order("id ASC").Limit(maxAgentSlots).Scan(&cancelling); scanErr != nil {
			return scanErr
		}
		for _, attempt := range cancelling {
			commands = append(commands, jobmodel.AgentCommand{
				Id: cancelCommandID(attempt.Id, attempt.LeaseToken), Type: "cancel", AttemptId: attempt.Id,
				Reason: "execution cancellation requested",
			})
		}
		switch {
		case agent.DrainRequested:
			commands = append(commands, jobmodel.AgentCommand{Id: drainCommandID(identity.AgentRecordId), Type: "drain", Reason: "agent drain requested"})
		case agent.Status == "offline":
			commands = append(commands, jobmodel.AgentCommand{Id: resumeCommandID(identity.AgentRecordId), Type: "resume", Reason: "agent resume requested"})
		}
		return nil
	})
	return commands, err
}

func (s *Service) AgentPoll(ctx context.Context, identity jobmodel.AgentIdentity, input jobmodel.AgentPollInput) (*jobmodel.AgentPollOutput, error) {
	if err := validateAgentRequest(identity, input.AgentId, input.Environment); err != nil {
		return nil, err
	}
	capabilities, err := validateAgentPollCapabilities(input.Capabilities)
	if err != nil {
		return nil, err
	}
	if err := validateAgentPollSlots(input.AvailableSlots); err != nil {
		return nil, err
	}
	output := &jobmodel.AgentPollOutput{Assignments: []jobmodel.AgentAssignment{}}
	if input.AvailableSlots <= 0 {
		return output, nil
	}
	limit := pollAssignmentLimit(input.AvailableSlots)
	waitSeconds := input.WaitSeconds
	if waitSeconds < 0 {
		waitSeconds = 0
	}
	if waitSeconds > s.runtimeConfig().LongPollTimeoutSecond {
		waitSeconds = s.runtimeConfig().LongPollTimeoutSecond
	}
	deadline := time.Now().Add(time.Duration(waitSeconds) * time.Second)
	for {
		if err := ensureActiveTenant(ctx, identity.TenantId); err != nil {
			return nil, err
		}
		var assignments []jobmodel.AgentAssignment
		err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
			var claimErr error
			assignments, claimErr = s.claimAgentAssignments(txCtx, tx, identity, capabilities, limit)
			return claimErr
		})
		if err != nil {
			return nil, err
		}
		if len(assignments) > 0 {
			output.Assignments = assignments
			return output, nil
		}
		if waitSeconds == 0 || !time.Now().Before(deadline) {
			return output, nil
		}
		timer := time.NewTimer(agentPollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func pollAssignmentLimit(available int) int {
	if available <= 0 {
		return 0
	}
	return min(available, maxPollAssignmentsPerResponse, maxPollAssignments)
}

func (s *Service) AgentStart(ctx context.Context, identity jobmodel.AgentIdentity, input jobmodel.AgentStartInput) error {
	if err := validateAgentRequest(identity, input.AgentId, identity.EnvironmentCode); err != nil {
		return err
	}
	startedAt, err := protocolTime(input.StartedAt)
	if err != nil {
		return inputError("job.start_time_invalid")
	}
	serverStartedAt := time.Now().UTC()
	if !protocolTimeWithinDeviation(startedAt, serverStartedAt, maxAgentClockDeviation) {
		return inputError("job.start_time_clock_skew")
	}
	return s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var attempt entity.JobExecutionAttempt
		if scanErr := optionalScanError(tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
			Where(do.JobExecutionAttempt{Id: input.AttemptId, TenantId: identity.TenantId}).
			LockUpdate().Scan(&attempt)); scanErr != nil {
			return scanErr
		}
		if !attemptIdentityMatches(attempt, identity, input.ExecutionId, input.ShardId, input.LeaseToken) {
			return businessError("job.lease_invalid")
		}
		if attempt.LeaseExpiresAt == nil || !attempt.LeaseExpiresAt.After(gtime.Now()) {
			return businessError("job.lease_expired")
		}
		if attempt.Status == jobmodel.ExecutionStatusRunning {
			return nil
		}
		if attempt.Status != jobmodel.ExecutionStatusDispatching {
			return businessError("job.not_startable")
		}
		var execution entity.JobExecution
		if scanErr := optionalScanError(tx.Model(dao.JobExecution.Table()).Ctx(txCtx).
			Where(do.JobExecution{Id: input.ExecutionId, TenantId: identity.TenantId, JobId: input.JobId}).
			Scan(&execution)); scanErr != nil {
			return scanErr
		}
		if execution.Id == 0 {
			return businessError("job.execution_not_found")
		}
		now := gtime.New(serverStartedAt)
		result, updateErr := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
			Where(do.JobExecutionAttempt{Id: input.AttemptId, TenantId: identity.TenantId, AgentId: identity.AgentRecordId,
				LeaseToken: input.LeaseToken, Status: jobmodel.ExecutionStatusDispatching}).
			Data(do.JobExecutionAttempt{Status: jobmodel.ExecutionStatusRunning, AcknowledgedAt: now, StartedAt: now, LastHeartbeatAt: now}).Update()
		if updateErr != nil {
			return updateErr
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return businessError("job.lease_invalid")
		}
		if _, updateErr = tx.Model(dao.JobExecutionShard.Table()).Ctx(txCtx).
			Where(do.JobExecutionShard{Id: input.ShardId, TenantId: identity.TenantId, ExecutionId: input.ExecutionId}).
			Data(do.JobExecutionShard{Status: jobmodel.ExecutionStatusRunning, AssignedAgentId: identity.AgentRecordId, StartedAt: now}).Update(); updateErr != nil {
			return updateErr
		}
		executionData := do.JobExecution{Status: jobmodel.ExecutionStatusRunning, StartedAt: now}
		timeoutSeconds := snapshotInt(execution.DefinitionSnapshot, "timeoutSeconds", 0)
		if timeoutSeconds > 0 {
			executionData.TimeoutAt = gtime.New(serverStartedAt.Add(time.Duration(timeoutSeconds) * time.Second))
		}
		_, updateErr = tx.Model(dao.JobExecution.Table()).Ctx(txCtx).
			Where(do.JobExecution{Id: input.ExecutionId, TenantId: identity.TenantId}).
			WhereIn("status", []string{jobmodel.ExecutionStatusQueued, jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning}).
			Data(executionData).Update()
		return updateErr
	})
}

func (s *Service) AgentRenew(ctx context.Context, identity jobmodel.AgentIdentity, input jobmodel.AgentRenewInput) (*jobmodel.AgentRenewOutput, error) {
	if err := validateAgentRequest(identity, input.AgentId, identity.EnvironmentCode); err != nil {
		return nil, err
	}
	if err := validateAgentRenewItems(input.Items); err != nil {
		return nil, err
	}
	output := &jobmodel.AgentRenewOutput{Items: make([]jobmodel.AgentRenewResult, 0, len(input.Items))}
	err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		now := time.Now().UTC()
		expiresAt := now.Add(time.Duration(s.runtimeConfig().LeaseSeconds) * time.Second)
		for _, item := range sortedByAttemptId(input.Items, func(item jobmodel.AgentLeaseRef) int64 { return item.AttemptId }) {
			entry := jobmodel.AgentRenewResult{AttemptId: item.AttemptId}
			result, updateErr := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
				Where(do.JobExecutionAttempt{Id: item.AttemptId, TenantId: identity.TenantId, AgentId: identity.AgentRecordId, LeaseToken: item.LeaseToken}).
				Where("status", jobmodel.ExecutionStatusRunning).
				Where("lease_expires_at>NOW()").Data(do.JobExecutionAttempt{
				LeaseExpiresAt: gtime.New(expiresAt), LastHeartbeatAt: gtime.New(now),
			}).Update()
			if updateErr != nil {
				return updateErr
			}
			if affected, _ := result.RowsAffected(); affected > 0 {
				entry.Accepted = true
				entry.LeaseExpiresAt = expiresAt.Format(time.RFC3339Nano)
			} else {
				entry.Reason = "stale lease or inactive attempt"
			}
			output.Items = append(output.Items, entry)
		}
		_, updateErr := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId}).Data(do.AgentNode{LastSeenAt: gtime.New(now)}).Update()
		return updateErr
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

func (s *Service) AgentLogs(ctx context.Context, identity jobmodel.AgentIdentity, input jobmodel.AgentLogsInput) error {
	if err := validateAgentRequest(identity, input.AgentId, identity.EnvironmentCode); err != nil {
		return err
	}
	if err := validateAgentLogChunks(input.Chunks, effectiveAgentLogChunkBytes(s.runtimeConfig().LogChunkMaxBytes)); err != nil {
		return err
	}
	executionIds := make(map[int64]struct{}, len(input.Chunks))
	defer func() {
		for executionId := range executionIds {
			s.notifyExecutionLogs(ctx, identity.TenantId, executionId)
		}
	}()
	terminalGrace := time.Duration(s.runtimeConfig().TerminalLogGraceSecond) * time.Second
	// 每个尝试一个短事务。某个尝试失败时 Agent 重传整批，前面已提交的块按序号识别为重复，不会重复写入或计费。
	for _, chunks := range agentLogChunksByAttempt(input.Chunks) {
		written := false
		err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
			for _, chunk := range chunks {
				appended, appendErr := appendAgentLogChunkTx(txCtx, tx, identity, chunk, terminalGrace)
				if appendErr != nil {
					return appendErr
				}
				written = written || appended
			}
			return nil
		})
		if err != nil {
			return err
		}
		if written {
			executionIds[chunks[0].ExecutionId] = struct{}{}
		}
	}
	return nil
}

func (s *Service) AgentComplete(ctx context.Context, identity jobmodel.AgentIdentity, input jobmodel.AgentCompleteInput) error {
	if err := validateAgentRequest(identity, input.AgentId, identity.EnvironmentCode); err != nil {
		return err
	}
	if err := validateAgentCompletionPayload(input.Output, input.Error); err != nil {
		return err
	}
	if !isAgentTerminalStatus(input.Status) {
		return inputError("job.completion_status_invalid")
	}
	finishedAt, err := protocolTime(input.FinishedAt)
	if err != nil {
		return inputError("job.finish_time_invalid")
	}
	serverFinishedAt := time.Now().UTC()
	if !protocolTimeWithinDeviation(finishedAt, serverFinishedAt, maxAgentClockDeviation) {
		return inputError("job.finish_time_clock_skew")
	}
	return s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		return s.completeAgentAttempt(txCtx, tx, identity, input, serverFinishedAt)
	})
}

func (s *Service) AgentCommandAck(ctx context.Context, identity jobmodel.AgentIdentity, input jobmodel.AgentCommandAckInput) error {
	if err := validateAgentRequest(identity, input.AgentId, identity.EnvironmentCode); err != nil {
		return err
	}
	if err := validateAgentCommandAckPayload(input); err != nil {
		return err
	}
	return s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		if input.CommandId == drainCommandID(identity.AgentRecordId) {
			if input.Status == "accepted" || input.Status == "completed" {
				// 节点发起的状态写入只能在 online/offline/draining 之间转换：消息处理前的重新认证和这次更新不在同一事务里，
				// 不带状态条件时，回执会把管理员刚设置的“停用”覆盖成“排空中”，节点随后就能重新接入。
				// 只在管理员仍要求排空时生效：回执迟于管理员“恢复”到达时不能把节点写回排空中。
				_, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
					Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId, DrainRequested: true}).
					WhereIn("status", []string{"online", "offline", "draining"}).
					Data(do.AgentNode{Status: "draining", LastSeenAt: gtime.Now()}).Update()
				return err
			}
			return nil
		}
		if input.CommandId == resumeCommandID(identity.AgentRecordId) {
			// The next report heartbeat is authoritative for online health. A control
			// ACK must not make an Agent online while the report channel is unavailable.
			return nil
		}
		attemptID, leaseToken, parseErr := parseCancelCommandID(input.CommandId)
		if parseErr != nil {
			return parseErr
		}
		count, countErr := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
			Where(do.JobExecutionAttempt{Id: attemptID, TenantId: identity.TenantId, AgentId: identity.AgentRecordId, LeaseToken: leaseToken}).Count()
		if countErr != nil {
			return countErr
		}
		if count == 0 {
			return credentialError("job.command_agent_mismatch")
		}
		return nil
	})
}

func (s *Service) TriggerAPI(ctx context.Context, identity jobmodel.TriggerIdentity, requestID string, params map[string]any) (*jobmodel.JobTriggerOutput, error) {
	if identity.ManagedAccess == nil || identity.TenantId == "" || identity.JobId <= 0 || identity.Status != jobmodel.StatusEnabled {
		return nil, credentialError("job.trigger_identity_invalid")
	}
	if params == nil {
		params = map[string]any{}
	}
	if err := validateTriggerParams(params); err != nil {
		return nil, err
	}
	if err := validateTriggerRequestId(requestID); err != nil {
		return nil, err
	}
	var output *jobmodel.JobTriggerOutput
	err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		if err := lockTenantJobQuotaTx(txCtx, tx, identity.TenantId); err != nil {
			return err
		}
		var job entity.JobDefinition
		if err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Fields("id,handler_type,api_trigger_enabled,status").Where(do.JobDefinition{Id: identity.JobId, TenantId: identity.TenantId}).LockUpdate().Scan(&job); err != nil && !isNoAssignmentError(err) {
			return err
		}

		access, err := systemopenapi.RefreshManagedOpenAPIAccessTx(txCtx, tx, *identity.ManagedAccess, systemopenapi.OpenAPIJobTrigger)
		if err != nil {
			return err
		}
		if access.TenantId != identity.TenantId || access.JobId != job.Id || !job.ApiTriggerEnabled || job.Status != jobmodel.StatusEnabled {
			return credentialError("job.trigger_job_unavailable")
		}
		// 公开接口不带调用方身份，签发时禁止绑定脚本类任务；任务事后改成脚本类型时在这里复核。
		if access.Public && isScriptHandler(job.HandlerType) {
			return credentialError("job.script_open_api_trigger_forbidden")
		}

		var triggerErr error
		output, triggerErr = s.triggerJobTx(txCtx, tx, identity.TenantId, identity.JobId, "api", strings.TrimSpace(requestID), params, 0, 0, nil, true)
		return triggerErr
	})
	return output, err
}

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
		Id int64 `json:"id"`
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
		if err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).As("a").Fields("a.id").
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

func (s *Service) completeAgentAttempt(ctx context.Context, tx gdb.TX, identity jobmodel.AgentIdentity, input jobmodel.AgentCompleteInput, finishedAt time.Time) error {
	var attempt entity.JobExecutionAttempt
	if err := optionalScanError(tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{Id: input.AttemptId, TenantId: identity.TenantId}).
		LockUpdate().Scan(&attempt)); err != nil {
		return err
	}
	if !attemptIdentityMatches(attempt, identity, input.ExecutionId, input.ShardId, input.LeaseToken) {
		return businessError("job.lease_invalid")
	}
	if isAgentTerminalStatus(attempt.Status) {
		if agentCompletionMatchesTerminal(attempt, input.Status) {
			return nil
		}
		return businessError("job.already_completed")
	}
	if attempt.LeaseExpiresAt == nil || !attempt.LeaseExpiresAt.After(gtime.Now()) {
		return businessError("job.lease_expired")
	}
	if attempt.Status != jobmodel.ExecutionStatusRunning && attempt.Status != jobmodel.ExecutionStatusCancelling {
		return businessError("job.not_completable")
	}
	if attempt.StartedAt != nil && finishedAt.Before(attempt.StartedAt.Time) {
		return inputError("job.finish_before_start")
	}
	var execution entity.JobExecution
	if err := optionalScanError(tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where(do.JobExecution{Id: input.ExecutionId, TenantId: identity.TenantId, JobId: input.JobId}).
		LockUpdate().Scan(&execution)); err != nil {
		return err
	}
	if execution.Id == 0 {
		return businessError("job.execution_not_found")
	}
	retryCount := snapshotInt(execution.DefinitionSnapshot, "retryCount", 0)
	retryIntervalSeconds := snapshotInt(execution.DefinitionSnapshot, "retryIntervalSeconds", 0)
	input.Status, input.Retryable, input.Error = normalizeCompletionStatus(attempt.Status, attempt.ErrorMessage, input.Status, input.Retryable, input.Error)
	resultPayload := gjson.New(map[string]any{
		"output": input.Output, "outputTruncated": input.OutputTruncated, "exitCode": input.ExitCode,
	})
	finished := gtime.New(finishedAt)
	if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{Id: attempt.Id, TenantId: identity.TenantId, AgentId: identity.AgentRecordId, LeaseToken: input.LeaseToken}).
		Data(do.JobExecutionAttempt{Status: input.Status, ExitCode: input.ExitCode, Retryable: input.Retryable,
			Result: resultPayload, ErrorMessage: input.Error, FinishedAt: finished}).Update(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job_execution_attempt SET lease_expires_at=NULL,updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2 AND agent_id=$3 AND lease_token=$4`,
		identity.TenantId, attempt.Id, identity.AgentRecordId, input.LeaseToken); err != nil {
		return err
	}
	wasTimeoutCancellation := attempt.Status == jobmodel.ExecutionStatusCancelling && attempt.ErrorMessage == executionTimeoutError
	retry := input.Retryable && execution.CancelRequestedAt == nil &&
		(attempt.Status != jobmodel.ExecutionStatusCancelling || wasTimeoutCancellation) && ShouldRetry(attempt.AttemptNo, retryCount, input.Status)
	if retry {
		retryPreferredAgentID, err := s.selectRetryPreferredAgent(ctx, tx, identity.TenantId, execution, attempt.AgentId)
		if err != nil {
			return err
		}
		nextAttemptID := snowflake.GenID()
		availableAt := finishedAt.Add(time.Duration(retryIntervalSeconds) * time.Second)
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Data(do.JobExecutionAttempt{
			Id: nextAttemptID, TenantId: identity.TenantId, ExecutionId: attempt.ExecutionId, ShardId: attempt.ShardId,
			AttemptNo: attempt.AttemptNo + 1, RetryOf: attempt.Id, Status: jobmodel.ExecutionStatusQueued,
			AvailableAt: gtime.New(availableAt), LeaseToken: 0, Retryable: true, Result: gjson.New(map[string]any{}),
		}).Insert(); err != nil {
			return err
		}
		if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).
			Where(do.JobExecutionShard{Id: attempt.ShardId, TenantId: identity.TenantId}).Data(do.JobExecutionShard{
			Status: jobmodel.ExecutionStatusQueued, CurrentAttempt: attempt.AttemptNo + 1,
			PreferredAgentId: retryPreferredAgentID, AssignedAgentId: 0,
			Result: resultPayload, ErrorMessage: input.Error,
		}).Update(); err != nil {
			return err
		}
		_, err = tx.Model(dao.JobExecution.Table()).Ctx(ctx).
			Where(do.JobExecution{Id: execution.Id, TenantId: identity.TenantId}).Data(do.JobExecution{
			Status: jobmodel.ExecutionStatusQueued, ErrorMessage: input.Error,
		}).Update()
		return err
	}
	if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).
		Where(do.JobExecutionShard{Id: attempt.ShardId, TenantId: identity.TenantId}).Data(do.JobExecutionShard{
		Status: input.Status, Result: resultPayload, ErrorMessage: input.Error, FinishedAt: finished,
	}).Update(); err != nil {
		return err
	}
	_, _, err := s.finalizeTerminalExecution(ctx, tx, identity.TenantId, execution.Id, input.Error, finishedAt)
	return err
}

func agentCompletionMatchesTerminal(attempt entity.JobExecutionAttempt, submittedStatus string) bool {
	return attempt.Status == submittedStatus ||
		(attempt.Status == jobmodel.ExecutionStatusTimedOut &&
			attempt.ErrorMessage == executionTimeoutError &&
			submittedStatus == jobmodel.ExecutionStatusCancelled)
}

func aggregateExecution(ctx context.Context, tx gdb.TX, tenantID string, executionID int64, finishedAt time.Time) (string, bool, error) {
	type shardStatus struct {
		Status string `json:"status"`
		Count  int    `json:"count"`
	}
	var rows []shardStatus
	if err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Fields("status,COUNT(*) AS count").
		Where(do.JobExecutionShard{TenantId: tenantID, ExecutionId: executionID}).
		Group("status").Scan(&rows); err != nil {
		return "", false, err
	}
	var total, succeeded, failed, timedOut, cancelled, skipped, active, cancelling int
	for _, row := range rows {
		total += row.Count
		switch row.Status {
		case jobmodel.ExecutionStatusSucceeded:
			succeeded += row.Count
		case jobmodel.ExecutionStatusFailed:
			failed += row.Count
		case jobmodel.ExecutionStatusTimedOut:
			timedOut += row.Count
		case jobmodel.ExecutionStatusCancelled:
			cancelled += row.Count
		case jobmodel.ExecutionStatusSkipped:
			skipped += row.Count
		case jobmodel.ExecutionStatusCancelling:
			cancelling += row.Count
			active += row.Count
		default:
			active += row.Count
		}
	}
	if total == 0 {
		return "", false, errors.New("执行记录没有分片")
	}
	progress := (total - active) * 100 / total
	if active > 0 {
		status := jobmodel.ExecutionStatusRunning
		if cancelling > 0 {
			status = jobmodel.ExecutionStatusCancelling
		}
		_, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).
			Where(do.JobExecution{Id: executionID, TenantId: tenantID}).Data(do.JobExecution{
			Status: status, Progress: progress, SuccessShards: succeeded, FailedShards: failed + timedOut,
		}).Update()
		return status, false, err
	}
	status := jobmodel.ExecutionStatusSucceeded
	switch {
	case failed > 0:
		status = jobmodel.ExecutionStatusFailed
	case timedOut > 0:
		status = jobmodel.ExecutionStatusTimedOut
	case cancelled > 0:
		status = jobmodel.ExecutionStatusCancelled
	case skipped == total:
		status = jobmodel.ExecutionStatusSkipped
	}
	// 汇总只读取每片的状态、退出码和截断后的输出摘要，不把完整输出读进内存；完整结果按分片查看。
	shards, err := loadExecutionResultShardsTx(ctx, tx, tenantID, executionID)
	if err != nil {
		return "", false, err
	}
	executionResult := buildExecutionResult(shards)
	result, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where(do.JobExecution{Id: executionID, TenantId: tenantID}).
		WhereIn("status", []string{jobmodel.ExecutionStatusQueued, jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).
		Data(do.JobExecution{
			Status: status, Progress: 100, SuccessShards: succeeded, FailedShards: failed + timedOut,
			Result: executionResult, FinishedAt: gtime.New(finishedAt),
		}).Update()
	if err != nil {
		return "", false, err
	}
	affected, err := result.RowsAffected()
	return status, affected > 0, err
}

// dependencyCascadeBudget 是一次依赖级联剩余可尝试触发的子任务数。被 discard_later 跳过的子执行当场结算、
// 同步触发自己的子任务，整条级联经 ctx 共用同一份预算。
type dependencyCascadeBudget struct {
	remaining int
}

type dependencyCascadeBudgetKey struct{}

func withDependencyCascadeBudget(ctx context.Context) (context.Context, *dependencyCascadeBudget) {
	if budget, ok := ctx.Value(dependencyCascadeBudgetKey{}).(*dependencyCascadeBudget); ok {
		return ctx, budget
	}
	budget := &dependencyCascadeBudget{remaining: dependencyCascadeTriggerBudget}
	return context.WithValue(ctx, dependencyCascadeBudgetKey{}, budget), budget
}

func (s *Service) triggerDependentJobs(ctx context.Context, tx gdb.TX, tenantID string, parentJobID, parentExecutionID int64, parentStatus string) error {
	var dependencies []entity.JobDependency
	if err := tx.Model(dao.JobDependency.Table()).Ctx(ctx).
		Where(do.JobDependency{TenantId: tenantID, ParentJobId: parentJobID, Status: jobmodel.StatusEnabled}).
		Order("sort ASC,id ASC").Scan(&dependencies); err != nil {
		return err
	}
	ctx, budget := withDependencyCascadeBudget(ctx)
	for _, dependency := range dependencies {
		if !dependencyMatches(dependency.Condition, parentStatus) {
			continue
		}
		if budget.remaining <= 0 {
			g.Log().Warningf(ctx, "任务中心依赖级联已达触发上限 %d，剩余子任务已跳过 tenant=%s parentJob=%d parentExecution=%d",
				dependencyCascadeTriggerBudget, tenantID, parentJobID, parentExecutionID)
			return nil
		}
		budget.remaining--
		requestID := fmt.Sprintf("%d:%d", parentExecutionID, dependency.Id)
		if _, err := s.triggerJobTx(ctx, tx, tenantID, dependency.ChildJobId, "parent", requestID,
			map[string]any{"parentExecutionId": strconv.FormatInt(parentExecutionID, 10)}, parentExecutionID, 0, nil, true); err != nil {
			if isJobQuotaExceeded(err) {
				// 依赖触发是尽力而为的软上限：配额检查先于任何写入，跳过子任务不影响父执行的结算、取消和调度事务。
				// 配额是租户级的，超出后整条级联剩余的子任务同样会被拒绝，直接跳过，不再逐个做触发前查询。
				g.Log().Warningf(ctx, "任务中心依赖触发超出配额，已跳过本次级联剩余的子任务 tenant=%s parentJob=%d parentExecution=%d childJob=%d reason=%s",
					tenantID, parentJobID, parentExecutionID, dependency.ChildJobId, err.Error())
				budget.remaining = 0
				return nil
			}
			if errors.Is(err, errScriptDependentNotAllowed) {
				g.Log().Warningf(ctx, "任务中心依赖触发的来源没有脚本任务权限，已跳过脚本或命令类子任务 tenant=%s parentJob=%d parentExecution=%d childJob=%d",
					tenantID, parentJobID, parentExecutionID, dependency.ChildJobId)
				continue
			}
			if shouldIgnoreDependentTriggerError(err) {
				continue
			}
			return err
		}
	}
	return nil
}

func shouldIgnoreDependentTriggerError(err error) bool {
	return errors.Is(err, errJobUnavailable) || errors.Is(err, errRuntimeEnvironmentUnavailable) || errors.Is(err, errScriptDependentNotAllowed)
}

func dependencyMatches(condition, parentStatus string) bool {
	return condition == "completed" ||
		(condition == "success" && parentStatus == jobmodel.ExecutionStatusSucceeded) ||
		(condition == "failure" && (parentStatus == jobmodel.ExecutionStatusFailed || parentStatus == jobmodel.ExecutionStatusTimedOut))
}

// createAlertEvents 为命中规则的每个接收人写入一条待投递事件。载荷只含任务名、执行 ID、状态和时间，
// 不包含 Agent 上报的错误文本：该文本可能来自被调用的目标服务，不能经平台发件账户转发给接收人。
func createAlertEvents(ctx context.Context, tx gdb.TX, tenantID string, execution entity.JobExecution, eventType string, occurredAt time.Time) error {
	jobID, executionID := execution.JobId, execution.Id
	var rules []entity.JobAlertRule
	// 全局规则的 job_id 为 0（列为 NOT NULL DEFAULT 0），匹配本租户所有任务。
	if err := tx.Model(dao.JobAlertRule.Table()).Ctx(ctx).
		Where("tenant_id=? AND status=? AND job_id IN (0,?)", tenantID, jobmodel.StatusEnabled, jobID).
		Order("id ASC").Scan(&rules); err != nil {
		return err
	}
	if len(rules) == 0 {
		return nil
	}
	remaining, err := remainingAlertEventCapacityTx(ctx, tx, tenantID, currentAlertRuntimeConfig().MaxAttempts)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		if !jsonArrayContains(rule.EventTypes, eventType) {
			continue
		}
		receivers, receiversErr := alertRuleReceiversTx(ctx, tx, tenantID, rule, executionID)
		if receiversErr != nil {
			return receiversErr
		}
		for _, receiver := range receivers {
			if remaining <= 0 {
				g.Log().Warningf(ctx, "任务中心待投递告警事件已达租户上限 %d，不再生成新事件 tenant=%s job=%d execution=%d",
					maxTenantPendingAlertEvents, tenantID, jobID, executionID)
				return nil
			}
			eventID := snowflake.GenID()
			encryptedReceiver, encryptErr := envelope.EncryptText(ctx, tenantID, eventID, PurposeAlertEventReceiver, receiver)
			if encryptErr != nil {
				return encryptErr
			}
			receiverFingerprint, fingerprintErr := AlertReceiverFingerprint(ctx, tenantID, rule.Id, rule.Channel, receiver)
			if fingerprintErr != nil {
				return fingerprintErr
			}
			dedupeKey := fmt.Sprintf("execution:%d:%s:rule:%d:receiver:%s", executionID, eventType, rule.Id, receiverFingerprint)
			payload := gjson.New(map[string]any{
				"executionId": strconv.FormatInt(executionID, 10), "jobName": execution.JobName, "status": eventType,
				"occurredAt": occurredAt.UTC().Format(time.RFC3339), "receiverFingerprint": receiverFingerprint,
			}).MustToJson()
			result, err := tx.ExecContext(ctx, `
					INSERT INTO job_alert_event
						(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload,retry_count,scheduled_at)
					SELECT $1::bigint,$2::varchar,$3::bigint,$4::bigint,$5::bigint,$6::varchar,$7::varchar,$8::text,$9::varchar,
						'queued',$10::jsonb,0,$11::timestamptz
					WHERE $12::integer=0 OR NOT EXISTS (
						SELECT 1 FROM job_alert_event previous
						WHERE previous.tenant_id=$2 AND previous.rule_id=$3 AND previous.event_type=$6
						AND previous.channel=$7 AND previous.payload->>'receiverFingerprint'=$13
						AND previous.created_at >= $11::timestamptz-($12::integer*INTERVAL '1 second')
					)
					ON CONFLICT (tenant_id,dedupe_key,channel) DO NOTHING
			`, eventID, tenantID, rule.Id, jobID, executionID, eventType, rule.Channel, encryptedReceiver, dedupeKey,
				payload, occurredAt, rule.CooldownSeconds, receiverFingerprint)
			if err != nil {
				return err
			}
			inserted, err := result.RowsAffected()
			if err != nil {
				return err
			}
			remaining -= int(inserted)
		}
	}
	return nil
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

func normalizeCompletionStatus(attemptStatus, attemptError, submittedStatus string, retryable bool, submittedError string) (string, bool, string) {
	if attemptStatus == jobmodel.ExecutionStatusCancelling && attemptError == executionTimeoutError && submittedStatus == jobmodel.ExecutionStatusCancelled {
		return jobmodel.ExecutionStatusTimedOut, true, executionTimeoutError
	}
	return submittedStatus, retryable, submittedError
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

func cancelCommandID(attemptID, leaseToken int64) string {
	return fmt.Sprintf("cancel:%d:%d", attemptID, leaseToken)
}

func drainCommandID(agentRecordID int64) string {
	return fmt.Sprintf("drain:%d", agentRecordID)
}

func resumeCommandID(agentRecordID int64) string {
	return fmt.Sprintf("resume:%d", agentRecordID)
}

func parseCancelCommandID(commandID string) (int64, int64, error) {
	parts := strings.Split(strings.TrimSpace(commandID), ":")
	if len(parts) != 3 || parts[0] != "cancel" {
		return 0, 0, inputError("job.command_id_invalid")
	}
	attemptID, err := parsePositiveInt64(parts[1], "job.command_attempt_id_invalid")
	if err != nil {
		return 0, 0, err
	}
	leaseToken, err := parsePositiveInt64(parts[2], "job.command_lease_token_invalid")
	if err != nil {
		return 0, 0, err
	}
	return attemptID, leaseToken, nil
}

func jsonArrayContains(value *gjson.Json, target string) bool {
	for _, item := range jsonStringArray(value) {
		if item == target {
			return true
		}
	}
	return false
}

func jsonStringArray(value *gjson.Json) []string {
	if value == nil {
		return nil
	}
	items := value.Array()
	result := make([]string, 0, len(items))
	for _, item := range items {
		text := strings.TrimSpace(fmt.Sprint(item))
		if text != "" {
			result = append(result, text)
		}
	}
	return result
}

func (s *Service) ManagedTrigger(ctx context.Context) (jobmodel.TriggerIdentity, error) {
	access, err := systemopenapi.CurrentOpenAPIAccess(ctx)
	if err != nil {
		return jobmodel.TriggerIdentity{}, err
	}
	return jobmodel.TriggerIdentity{TenantId: access.TenantId, JobId: access.JobId, Status: jobmodel.StatusEnabled, TokenId: access.Key, ManagedAccess: &access}, nil
}
