package jobcenter

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	coreService "vogo/internal/service"
	"vogo/utility"
)

const (
	agentPollInterval      = 250 * time.Millisecond
	maxAgentClockDeviation = 5 * time.Minute
)

func (s *Service) AuthenticateAgent(ctx context.Context, bearer string) (jobmodel.AgentIdentity, error) {
	var identity jobmodel.AgentIdentity
	tokenID, err := ParseCredentialID(bearer, AgentTokenPrefix)
	if err != nil {
		return identity, credentialError("Agent 凭证无效")
	}
	var locator struct {
		TenantId             string `json:"tenant_id"`
		RuntimeEnvironmentId int64  `json:"runtime_environment_id"`
		NodeId               int64  `json:"node_id"`
		AgentType            string `json:"agent_type"`
		Status               string `json:"status"`
	}
	if err = s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		return optionalScanError(dbmodel.PublicTX(txCtx, tx, dao.AgentIdentityLocator).
			Fields("tenant_id,runtime_environment_id,node_id,agent_type,status").
			Where(do.AgentIdentityLocator{TokenId: tokenID}).Scan(&locator))
	}); err != nil {
		return identity, err
	}
	if locator.TenantId == "" || locator.RuntimeEnvironmentId <= 0 || locator.NodeId <= 0 || locator.AgentType != "task" || locator.Status != "active" {
		return identity, credentialError("Agent 凭证无效")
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
			return credentialError("Agent 凭证无效")
		}
		var environment entity.AgentRuntimeEnvironment
		if scanErr := optionalScanError(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: agent.RuntimeEnvironmentId, TenantId: locator.TenantId, Status: jobmodel.StatusEnabled}).
			Scan(&environment)); scanErr != nil {
			return scanErr
		}
		if environment.Id == 0 {
			return credentialError("Agent 运行环境不存在或未启用")
		}
		var configuration entity.AgentConfiguration
		if scanErr := optionalScanError(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{TenantId: locator.TenantId, RuntimeEnvironmentId: environment.Id, AgentType: locator.AgentType, Status: jobmodel.StatusEnabled}).
			Scan(&configuration)); scanErr != nil {
			return scanErr
		}
		if configuration.Id == 0 {
			return credentialError("Task Agent 配置不存在或未启用")
		}
		identity = jobmodel.AgentIdentity{
			TenantId: locator.TenantId, AgentRecordId: agent.Id, MachineId: agent.MachineId, AgentId: agent.AgentId,
			RuntimeEnvironmentId: environment.Id, EnvironmentCode: environment.Code, Status: agent.Status,
		}
		return nil
	})
	return identity, err
}

func (s *Service) AuthenticateTrigger(ctx context.Context, bearer string) (jobmodel.TriggerIdentity, error) {
	var identity jobmodel.TriggerIdentity
	tokenID, err := ParseCredentialID(bearer, TriggerTokenPrefix)
	if err != nil {
		return identity, credentialError("任务触发凭证无效")
	}
	var locator struct {
		TenantId string `json:"tenant_id"`
		JobId    int64  `json:"job_id"`
		Status   string `json:"status"`
	}
	if err = s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		return optionalScanError(dbmodel.PublicTX(txCtx, tx, dao.JobTriggerIdentityLocator).
			Fields("tenant_id,job_id,status").Where(do.JobTriggerIdentityLocator{TokenId: tokenID}).Scan(&locator))
	}); err != nil {
		return identity, err
	}
	if locator.TenantId == "" || locator.JobId <= 0 || locator.Status != "active" {
		return identity, credentialError("任务触发凭证无效")
	}
	if err = ensureActiveTenant(ctx, locator.TenantId); err != nil {
		return identity, err
	}
	err = s.withTenant(ctx, locator.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var job entity.JobDefinition
		if scanErr := optionalScanError(tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
			Where(do.JobDefinition{Id: locator.JobId, TenantId: locator.TenantId, ApiTokenId: tokenID}).
			Scan(&job)); scanErr != nil {
			return scanErr
		}
		if job.Id == 0 || job.Status != jobmodel.StatusEnabled || !job.ApiTriggerEnabled ||
			!VerifyCredential(bearer, job.ApiTokenHash) {
			return credentialError("任务触发凭证无效")
		}
		if err := coreService.CheckOpenAPIRoleTx(txCtx, tx, locator.TenantId, job.ApiRoleId, coreService.OpenAPIJobTrigger); err != nil {
			return err
		}
		identity = jobmodel.TriggerIdentity{TenantId: locator.TenantId, JobId: job.Id, Status: job.Status, TokenId: tokenID}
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
			return credentialError("Agent 已停用或不存在")
		}
		activeAttempts, countErr := countAgentActiveAttempts(txCtx, tx, identity.TenantId, identity.AgentRecordId)
		if countErr != nil {
			return countErr
		}
		status := "online"
		if agent.Status == "draining" {
			status = "draining"
		}
		now := gtime.Now()
		_, updateErr := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId}).Data(do.AgentNode{
			Hostname: strings.TrimSpace(input.Hostname), Ip: strings.TrimSpace(input.Ip), Version: strings.TrimSpace(input.Version),
			Os: strings.TrimSpace(input.Os), Arch: strings.TrimSpace(input.Arch), Labels: gjson.New(labels),
			Capabilities: gjson.New(capabilities), TotalSlots: input.TotalSlots,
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
			return credentialError("Agent 已停用或不存在")
		}
		activeAttempts, countErr := countAgentActiveAttempts(txCtx, tx, identity.TenantId, identity.AgentRecordId)
		if countErr != nil {
			return countErr
		}
		status := reconcileAgentDrainState(agent.Status, input.Draining)
		now := gtime.Now()
		if _, updateErr := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId}).Data(do.AgentNode{
			TotalSlots:     input.TotalSlots,
			AvailableSlots: effectiveAgentAvailableSlots(input.TotalSlots, input.AvailableSlots, activeAttempts),
			Status:         status, LastSeenAt: now,
		}).Update(); updateErr != nil {
			return updateErr
		}
		for _, running := range input.Running {
			result, updateErr := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
				Where(do.JobExecutionAttempt{Id: running.AttemptId, TenantId: identity.TenantId, ExecutionId: running.ExecutionId,
					ShardId: running.ShardId, AgentId: identity.AgentRecordId, LeaseToken: running.LeaseToken}).
				WhereIn("status", []string{jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).
				Data(do.JobExecutionAttempt{LastHeartbeatAt: now}).Update()
			if updateErr != nil {
				return updateErr
			}
			if affected, _ := result.RowsAffected(); affected == 0 {
				return businessErrorf("执行尝试 %d 的租约已失效", running.AttemptId)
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
			return credentialError("Agent 已停用或不存在")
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
		switch agent.Status {
		case "draining":
			commands = append(commands, jobmodel.AgentCommand{Id: drainCommandID(identity.AgentRecordId), Type: "drain", Reason: "agent drain requested"})
		case "offline":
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
		return inputError("任务开始时间无效")
	}
	serverStartedAt := time.Now().UTC()
	if !protocolTimeWithinDeviation(startedAt, serverStartedAt, maxAgentClockDeviation) {
		return inputError("Agent 开始时间与服务端时钟偏差过大")
	}
	return s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var attempt entity.JobExecutionAttempt
		if scanErr := optionalScanError(tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
			Where(do.JobExecutionAttempt{Id: input.AttemptId, TenantId: identity.TenantId}).
			LockUpdate().Scan(&attempt)); scanErr != nil {
			return scanErr
		}
		if !attemptIdentityMatches(attempt, identity, input.ExecutionId, input.ShardId, input.LeaseToken) {
			return businessError("任务租约已失效")
		}
		if attempt.LeaseExpiresAt == nil || !attempt.LeaseExpiresAt.After(gtime.Now()) {
			return businessError("任务租约已过期")
		}
		if attempt.Status == jobmodel.ExecutionStatusRunning {
			return nil
		}
		if attempt.Status != jobmodel.ExecutionStatusDispatching {
			return businessError("任务不处于可启动状态")
		}
		var execution entity.JobExecution
		if scanErr := optionalScanError(tx.Model(dao.JobExecution.Table()).Ctx(txCtx).
			Where(do.JobExecution{Id: input.ExecutionId, TenantId: identity.TenantId, JobId: input.JobId}).
			Scan(&execution)); scanErr != nil {
			return scanErr
		}
		if execution.Id == 0 {
			return businessError("执行记录不存在")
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
			return businessError("任务租约已失效")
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
		for _, item := range input.Items {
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
	err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		for _, chunk := range input.Chunks {
			var attempt entity.JobExecutionAttempt
			if scanErr := optionalScanError(tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
				Where(do.JobExecutionAttempt{Id: chunk.AttemptId, TenantId: identity.TenantId, ExecutionId: chunk.ExecutionId,
					ShardId: chunk.ShardId, AgentId: identity.AgentRecordId, LeaseToken: chunk.LeaseToken}).
				Scan(&attempt)); scanErr != nil {
				return scanErr
			}
			if attempt.Id == 0 {
				return businessErrorf("执行尝试 %d 的租约已失效", chunk.AttemptId)
			}
			if !canAppendAttemptLog(attempt, time.Now().UTC(), time.Duration(s.runtimeConfig().TerminalLogGraceSecond)*time.Second) {
				return businessErrorf("执行尝试 %d 的租约已失效或状态不允许追加日志", chunk.AttemptId)
			}
			var execution entity.JobExecution
			if scanErr := optionalScanError(tx.Model(dao.JobExecution.Table()).Ctx(txCtx).
				Where(do.JobExecution{Id: chunk.ExecutionId, TenantId: identity.TenantId, JobId: chunk.JobId}).
				Scan(&execution)); scanErr != nil {
				return scanErr
			}
			if execution.Id == 0 {
				return businessError("日志关联的执行记录不存在")
			}
			loggedAt, parseErr := protocolTime(chunk.CreatedAt)
			if parseErr != nil {
				return inputError("日志时间无效")
			}
			if _, execErr := tx.ExecContext(txCtx, `
				INSERT INTO job_log_chunk
					(id,tenant_id,execution_id,shard_id,attempt_id,seq,stream,level,content,logged_at,created_by,updated_by)
				VALUES ($1,$2,$3,NULLIF($4::bigint,0::bigint),$5,$6,$7,'info',$8,$9,0,0)
				ON CONFLICT (tenant_id,attempt_id,seq) WHERE deleted_at IS NULL DO NOTHING
			`, utility.GenID(), identity.TenantId, chunk.ExecutionId, chunk.ShardId, chunk.AttemptId,
				int64(chunk.Seq), chunk.Stream, chunk.Content, loggedAt); execErr != nil {
				return execErr
			}
			executionIds[chunk.ExecutionId] = struct{}{}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for executionId := range executionIds {
		s.notifyExecutionLogs(identity.TenantId, executionId)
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
		return inputError("任务完成状态无效")
	}
	finishedAt, err := protocolTime(input.FinishedAt)
	if err != nil {
		return inputError("任务完成时间无效")
	}
	serverFinishedAt := time.Now().UTC()
	if !protocolTimeWithinDeviation(finishedAt, serverFinishedAt, maxAgentClockDeviation) {
		return inputError("Agent 完成时间与服务端时钟偏差过大")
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
				_, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
					Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId}).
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
			return credentialError("命令与当前 Agent 不匹配")
		}
		return nil
	})
}

func (s *Service) TriggerAPI(ctx context.Context, identity jobmodel.TriggerIdentity, requestID string, params map[string]any) (*jobmodel.JobTriggerOutput, error) {
	if identity.TenantId == "" || identity.JobId <= 0 || identity.Status != jobmodel.StatusEnabled {
		return nil, credentialError("任务触发身份无效")
	}
	if params == nil {
		params = map[string]any{}
	}
	if err := validateTriggerParams(params); err != nil {
		return nil, err
	}
	var output *jobmodel.JobTriggerOutput
	err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var job entity.JobDefinition
		if err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Fields("id,api_role_id,api_trigger_enabled,api_token_id,status").Where(do.JobDefinition{Id: identity.JobId, TenantId: identity.TenantId}).LockUpdate().Scan(&job); err != nil {
			return err
		}

		if identity.ManagedAccess != nil {
			access, err := coreService.RefreshManagedOpenAPIAccessTx(txCtx, tx, *identity.ManagedAccess, coreService.OpenAPIJobTrigger)
			if err != nil {
				return err
			}
			if access.JobId != job.Id || job.Status != jobmodel.StatusEnabled {
				return credentialError("任务已停用或授权范围已变化")
			}
		} else {
			if job.Id == 0 || identity.TokenId == "" || job.ApiTokenId != identity.TokenId || !job.ApiTriggerEnabled || job.Status != jobmodel.StatusEnabled {
				return credentialError("任务触发凭证已撤销或失效")
			}
			if err := coreService.CheckOpenAPIRoleTx(txCtx, tx, identity.TenantId, job.ApiRoleId, coreService.OpenAPIJobTrigger); err != nil {
				return err
			}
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
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, err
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
	for claimIndex := 0; claimIndex < limit; claimIndex++ {
		var candidate candidate
		if err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).As("a").Fields("a.id").
			InnerJoin(dao.JobExecutionShard.Table()+" s", "s.id=a.shard_id AND s.tenant_id=a.tenant_id AND s.deleted_at IS NULL").
			InnerJoin(dao.JobExecution.Table()+" e", "e.id=a.execution_id AND e.tenant_id=a.tenant_id AND e.deleted_at IS NULL").
			Where("a.tenant_id", identity.TenantId).Where("a.status", jobmodel.ExecutionStatusQueued).
			Where("a.available_at<=NOW()").Where("e.runtime_environment_id", identity.RuntimeEnvironmentId).
			WhereIn("e.definition_snapshot->>'handlerType'", capabilities).
			Where("?::jsonb @> COALESCE(e.definition_snapshot->'agentSelector','{}'::jsonb)", agentLabels).
			Where(`(COALESCE(s.preferred_agent_id,0) IN (0,?) OR NOT EXISTS (
				SELECT 1 FROM agent_node pa WHERE pa.id=s.preferred_agent_id AND pa.tenant_id=s.tenant_id
				AND pa.status='online' AND pa.available_slots>0 AND pa.deleted_at IS NULL
				AND pa.capabilities @> jsonb_build_array(e.definition_snapshot->>'handlerType')
				AND pa.labels @> COALESCE(e.definition_snapshot->'agentSelector','{}'::jsonb)))`, identity.AgentRecordId).
			Where(`(SELECT COUNT(*) FROM job_execution_attempt ga
				JOIN job_execution ge ON ge.id=ga.execution_id AND ge.tenant_id=ga.tenant_id
				WHERE ga.tenant_id=a.tenant_id AND ge.runtime_environment_id=e.runtime_environment_id
				AND ga.status IN(?) AND ga.deleted_at IS NULL AND ge.deleted_at IS NULL) <
				(SELECT max_concurrency FROM agent_configuration gg
				 WHERE gg.runtime_environment_id=e.runtime_environment_id AND gg.tenant_id=e.tenant_id
				 AND gg.agent_type='task' AND gg.status='enabled' AND gg.deleted_at IS NULL)`, activeStatuses).
			Where(`(SELECT COUNT(*) FROM job_execution_attempt ja
				JOIN job_execution je ON je.id=ja.execution_id AND je.tenant_id=ja.tenant_id
				WHERE ja.tenant_id=a.tenant_id AND je.job_id=e.job_id
				AND ja.status IN(?) AND ja.deleted_at IS NULL AND je.deleted_at IS NULL) <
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
		now := time.Now().UTC()
		expiresAt := now.Add(time.Duration(s.runtimeConfig().LeaseSeconds) * time.Second)
		result, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
			Where(do.JobExecutionAttempt{Id: candidate.Id, TenantId: identity.TenantId, Status: jobmodel.ExecutionStatusQueued}).
			Data(do.JobExecutionAttempt{Status: jobmodel.ExecutionStatusDispatching, AgentId: identity.AgentRecordId,
				LeaseToken: gdb.Raw("lease_token + 1"), LeaseExpiresAt: gtime.New(expiresAt), DispatchedAt: gtime.New(now)}).Update()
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
			Definition     *gjson.Json `json:"definition_snapshot"`
			TriggerKey     string      `json:"trigger_key"`
		}
		var row assignmentRow
		if err = tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).As("a").
			Fields(`a.id AS attempt_id,a.attempt_no,a.lease_token,a.lease_expires_at,
				e.id AS execution_id,e.job_id,e.trigger_key,
				s.id AS shard_id,s.shard_index,s.shard_total,
				e.definition_snapshot`).
			InnerJoin(dao.JobExecutionShard.Table()+" s", "s.id=a.shard_id AND s.tenant_id=a.tenant_id").
			InnerJoin(dao.JobExecution.Table()+" e", "e.id=a.execution_id AND e.tenant_id=a.tenant_id").
			Where("a.id", candidate.Id).Where("a.tenant_id", identity.TenantId).Scan(&row); err != nil {
			return nil, err
		}
		handlerType, handlerParams, timeoutSeconds := "", gjson.New(map[string]any{}), 0
		if row.Definition != nil {
			handlerType = row.Definition.Get("handlerType", handlerType).String()
			plainHandlerParams, _, decryptErr := jobpayload.DecryptJSONObject(key, identity.TenantId, row.JobId, jobpayload.PurposeExecutionHandlerParams, row.Definition.Get("handlerParams", map[string]any{}).Map())
			if decryptErr != nil {
				return nil, decryptErr
			}
			handlerParams = gjson.New(plainHandlerParams)
			timeoutSeconds = row.Definition.Get("timeoutSeconds", timeoutSeconds).Int()
		}
		payload, err := assignmentPayload(handlerParams)
		if err != nil {
			return nil, err
		}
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
			HandlerName: handlerType, Payload: payload, TimeoutSeconds: timeoutSeconds, DeadlineAt: deadlineAt,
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
		return businessError("任务租约已失效")
	}
	if isAgentTerminalStatus(attempt.Status) {
		if agentCompletionMatchesTerminal(attempt, input.Status) {
			return nil
		}
		return businessError("任务已由其他结果完成")
	}
	if attempt.LeaseExpiresAt == nil || !attempt.LeaseExpiresAt.After(gtime.Now()) {
		return businessError("任务租约已过期")
	}
	if attempt.Status != jobmodel.ExecutionStatusRunning && attempt.Status != jobmodel.ExecutionStatusCancelling {
		return businessError("任务不处于可完成状态")
	}
	if attempt.StartedAt != nil && finishedAt.Before(attempt.StartedAt.Time) {
		return inputError("任务完成时间早于开始时间")
	}
	var execution entity.JobExecution
	if err := optionalScanError(tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where(do.JobExecution{Id: input.ExecutionId, TenantId: identity.TenantId, JobId: input.JobId}).
		LockUpdate().Scan(&execution)); err != nil {
		return err
	}
	if execution.Id == 0 {
		return businessError("执行记录不存在")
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
	retry := input.Retryable && (attempt.Status != jobmodel.ExecutionStatusCancelling || wasTimeoutCancellation) && ShouldRetry(attempt.AttemptNo, retryCount, input.Status)
	if retry {
		retryPreferredAgentID, err := s.selectRetryPreferredAgent(ctx, tx, identity.TenantId, execution, attempt.AgentId)
		if err != nil {
			return err
		}
		nextAttemptID := utility.GenID()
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

type executionResultShard struct {
	Index  int
	Status string
	Result *gjson.Json
}

func buildExecutionResult(shards []executionResultShard) *gjson.Json {
	if len(shards) == 0 {
		return gjson.New(map[string]any{})
	}
	ordered := append([]executionResultShard(nil), shards...)
	sort.SliceStable(ordered, func(left, right int) bool {
		return ordered[left].Index < ordered[right].Index
	})
	if len(ordered) == 1 {
		if ordered[0].Result == nil {
			return gjson.New(map[string]any{})
		}
		return gjson.New(ordered[0].Result.Map())
	}
	items := make([]map[string]any, 0, len(ordered))
	for _, shard := range ordered {
		result := map[string]any{}
		if shard.Result != nil {
			result = shard.Result.Map()
		}
		items = append(items, map[string]any{
			"index": shard.Index, "status": shard.Status, "result": result,
		})
	}
	return gjson.New(map[string]any{"shards": items})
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
		return "", false, internalError("执行记录没有分片")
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
	var shardRows []struct {
		ShardIndex int         `json:"shard_index"`
		Status     string      `json:"status"`
		Result     *gjson.Json `json:"result"`
	}
	if err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Fields("shard_index,status,result").
		Where(do.JobExecutionShard{TenantId: tenantID, ExecutionId: executionID}).
		Order("shard_index ASC,id ASC").Scan(&shardRows); err != nil {
		return "", false, err
	}
	shards := make([]executionResultShard, 0, len(shardRows))
	for _, row := range shardRows {
		shards = append(shards, executionResultShard{Index: row.ShardIndex, Status: row.Status, Result: row.Result})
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

func (s *Service) triggerDependentJobs(ctx context.Context, tx gdb.TX, tenantID string, parentJobID, parentExecutionID int64, parentStatus string) error {
	var dependencies []entity.JobDependency
	if err := tx.Model(dao.JobDependency.Table()).Ctx(ctx).
		Where(do.JobDependency{TenantId: tenantID, ParentJobId: parentJobID, Status: jobmodel.StatusEnabled}).
		Order("sort ASC,id ASC").Scan(&dependencies); err != nil {
		return err
	}
	for _, dependency := range dependencies {
		if !dependencyMatches(dependency.Condition, parentStatus) {
			continue
		}
		requestID := fmt.Sprintf("%d:%d", parentExecutionID, dependency.Id)
		if _, err := s.triggerJobTx(ctx, tx, tenantID, dependency.ChildJobId, "parent", requestID,
			map[string]any{"parentExecutionId": strconv.FormatInt(parentExecutionID, 10)}, parentExecutionID, 0, nil, true); err != nil {
			if shouldIgnoreDependentTriggerError(err) {
				continue
			}
			return err
		}
	}
	return nil
}

func shouldIgnoreDependentTriggerError(err error) bool {
	return errors.Is(err, errJobUnavailable) || errors.Is(err, errRuntimeEnvironmentUnavailable)
}

func dependencyMatches(condition, parentStatus string) bool {
	return condition == "completed" ||
		(condition == "success" && parentStatus == jobmodel.ExecutionStatusSucceeded) ||
		(condition == "failure" && (parentStatus == jobmodel.ExecutionStatusFailed || parentStatus == jobmodel.ExecutionStatusTimedOut))
}

func createAlertEvents(ctx context.Context, tx gdb.TX, tenantID string, jobID, executionID int64, eventType, errorMessage string, occurredAt time.Time) error {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return err
	}
	var rules []entity.JobAlertRule
	if err := tx.Model(dao.JobAlertRule.Table()).Ctx(ctx).
		Where("tenant_id=? AND status=? AND (job_id IS NULL OR job_id=?)", tenantID, jobmodel.StatusEnabled, jobID).
		Order("id ASC").Scan(&rules); err != nil {
		return err
	}
	for _, rule := range rules {
		if !jsonArrayContains(rule.EventTypes, eventType) {
			continue
		}
		storedReceivers := jsonStringArray(rule.Receivers)
		for _, storedReceiver := range storedReceivers {
			receiver, _, decryptErr := jobpayload.DecryptText(key, tenantID, rule.Id, jobpayload.PurposeAlertRuleReceiver, storedReceiver)
			if decryptErr != nil {
				return decryptErr
			}
			if !alertReceiverMatchesChannel(rule.Channel, receiver) {
				continue
			}
			eventID := utility.GenID()
			encryptedReceiver, encryptErr := jobpayload.EncryptText(key, tenantID, eventID, jobpayload.PurposeAlertEventReceiver, receiver)
			if encryptErr != nil {
				return encryptErr
			}
			receiverFingerprint := alertReceiverFingerprint(key, tenantID, rule.Id, rule.Channel, receiver)
			dedupeKey := fmt.Sprintf("execution:%d:%s:rule:%d:receiver:%s", executionID, eventType, rule.Id, receiverFingerprint)
			payload := gjson.New(map[string]any{
				"executionId": strconv.FormatInt(executionID, 10), "status": eventType, "error": errorMessage,
				"receiverFingerprint": receiverFingerprint,
			}).MustToJson()
			if _, err := tx.ExecContext(ctx, `
					INSERT INTO job_alert_event
						(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload,retry_count,scheduled_at,created_by,updated_by)
					SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,'queued',$10::jsonb,0,$11,0,0
					WHERE $12=0 OR NOT EXISTS (
						SELECT 1 FROM job_alert_event previous
						WHERE previous.tenant_id=$2 AND previous.rule_id=$3 AND previous.event_type=$6
						AND previous.channel=$7 AND previous.payload->>'receiverFingerprint'=$13 AND previous.deleted_at IS NULL
						AND previous.created_at >= $11-($12*INTERVAL '1 second')
					)
					ON CONFLICT (tenant_id,dedupe_key,channel) WHERE deleted_at IS NULL DO NOTHING
			`, eventID, tenantID, rule.Id, jobID, executionID, eventType, rule.Channel, encryptedReceiver, dedupeKey,
				payload, occurredAt, rule.CooldownSeconds, receiverFingerprint); err != nil {
				return err
			}
		}
	}
	return nil
}

func alertReceiverFingerprint(key []byte, tenantID string, ruleID int64, channel, receiver string) string {
	fingerprint, _ := jobpayload.AlertReceiverFingerprint(key, tenantID, ruleID, channel, receiver)
	return fingerprint
}

func validateAgentRequest(identity jobmodel.AgentIdentity, agentID, environment string) error {
	if identity.TenantId == "" || identity.AgentRecordId <= 0 || identity.AgentId == "" || identity.RuntimeEnvironmentId <= 0 {
		return credentialError("Agent 身份无效")
	}
	if strings.TrimSpace(agentID) != identity.AgentId {
		return credentialError("Agent ID 与凭证不匹配")
	}
	if strings.TrimSpace(environment) != "" && strings.TrimSpace(environment) != identity.EnvironmentCode {
		return credentialError("运行环境与凭证不匹配")
	}
	return nil
}

func normalizeCapabilities(items []string) []string {
	allowed := map[string]struct{}{
		"http": {}, "command": {}, "shell": {}, "python": {}, "nodejs": {}, "php": {}, "powershell": {},
	}
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.ToLower(strings.TrimSpace(item))
		if _, ok := allowed[item]; !ok {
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

func reconcileAgentDrainState(storedStatus string, reportedDraining bool) string {
	switch {
	case storedStatus == "draining" && !reportedDraining:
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

// assignmentPayload is intentionally built only from the immutable definition
// snapshot. Trigger params are audit metadata and cannot alter executable fields.
func assignmentPayload(handlerParams *gjson.Json) (json.RawMessage, error) {
	payload := make(map[string]any)
	if handlerParams != nil {
		for key, value := range handlerParams.Map() {
			payload[key] = value
		}
	}
	encoded, err := json.Marshal(payload)
	return json.RawMessage(encoded), err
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
		return 0, 0, inputError("命令 ID 无效")
	}
	attemptID, err := parsePositiveInt64(parts[1], "命令执行尝试 ID")
	if err != nil {
		return 0, 0, err
	}
	leaseToken, err := parsePositiveInt64(parts[2], "命令租约令牌")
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
	access, err := coreService.CurrentOpenAPIAccess(ctx)
	if err != nil {
		return jobmodel.TriggerIdentity{}, err
	}
	return jobmodel.TriggerIdentity{TenantId: access.TenantId, JobId: access.JobId, Status: jobmodel.StatusEnabled, TokenId: access.Key, ManagedAccess: &access}, nil
}
