package jobcenter

import (
	scriptspec "vogo-agent-scriptspec"

	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	systemopenapi "vogo/internal/service/system/openapi"
)

const (
	// agentPollInterval 是一次长轮询里两次认领之间的最短间隔：任务很密时被连续唤醒，也不会查得更勤。
	agentPollInterval = 250 * time.Millisecond
	// agentPollFallbackInterval 是没有被唤醒时重新查一次的间隔，兜底节点间通知丢失（Redis 故障）、首选节点独占期满等情形。
	agentPollFallbackInterval = 2 * time.Second
	// AgentCommandRecheckInterval 是 control 通道没有收到通知时重查命令的间隔，兜底通知丢失。
	AgentCommandRecheckInterval = 5 * time.Second
	maxAgentClockDeviation      = 5 * time.Minute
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
		availableSlots := effectiveAgentAvailableSlots(input.TotalSlots, input.AvailableSlots, activeAttempts)
		if _, updateErr := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId}).Data(do.AgentNode{
			TotalSlots: input.TotalSlots, AvailableSlots: availableSlots,
			Status: status, LastSeenAt: now,
		}).Update(); updateErr != nil {
			return updateErr
		}
		// 空闲槽位变多或刚恢复在线：它自己的长轮询可能正等着，现在才领得到任务。
		if status == "online" && (agent.Status != status || availableSlots > agent.AvailableSlots) {
			s.notifyAgents(txCtx, assignmentTopic(identity.TenantId, identity.RuntimeEnvironmentId))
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
	// 先登记再查：查完到开始等之间出现的新任务也会唤醒，不会漏。
	wake, stopWatching := s.agentWakes.watch(assignmentTopic(identity.TenantId, identity.RuntimeEnvironmentId))
	defer stopWatching()
	for {
		attemptedAt := time.Now()
		if err := ensureActiveTenant(ctx, identity.TenantId); err != nil {
			return nil, err
		}
		var assignments []jobmodel.AgentAssignment
		recheckAfter := agentPollFallbackInterval
		err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
			untilDue, queued, dueErr := untilNextQueuedAttempt(txCtx, tx, identity.TenantId)
			if dueErr != nil || !queued {
				return dueErr
			}
			if untilDue > 0 {
				recheckAfter = min(untilDue, agentPollFallbackInterval)
				return nil
			}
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
		remaining := time.Until(deadline)
		if waitSeconds == 0 || remaining <= 0 {
			return output, nil
		}
		if err := waitForAgentWake(ctx, wake, attemptedAt.Add(agentPollInterval), min(recheckAfter, remaining)); err != nil {
			return nil, err
		}
	}
}

// untilNextQueuedAttempt 返回这个租户最早的排队尝试还要多久才能领取（已到时间的不大于 0），没有排队的返回 false。
// 只按索引读一行、不加锁：没有任务时长轮询到这里为止，不去锁节点、配置和整个环境，也不占事务号。
func untilNextQueuedAttempt(ctx context.Context, tx gdb.TX, tenantID string) (time.Duration, bool, error) {
	seconds, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{TenantId: tenantID, Status: jobmodel.ExecutionStatusQueued}).
		Fields("EXTRACT(EPOCH FROM MIN(available_at)-NOW())").Value()
	if err != nil || seconds.IsNil() {
		return 0, false, err
	}
	return time.Duration(seconds.Float64() * float64(time.Second)), true, nil
}

// waitForAgentWake 等到被唤醒或过了 timeout；被唤醒时也不早于 notBefore 返回。
func waitForAgentWake(ctx context.Context, wake <-chan struct{}, notBefore time.Time, timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	case <-wake:
	}
	pause := time.NewTimer(time.Until(notBefore))
	defer pause.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-pause.C:
		return nil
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
	// 只拒绝比服务端时间晚太多的（Agent 时钟快了）：完成会在 Agent 本地排队很久才送到（租户维护期间被拒后稍后重报、断网），
	// 早多少都正常。记下的完成时间用服务端时间，Agent 报的只用来核对时钟。
	if finishedAt.After(serverFinishedAt.Add(maxAgentClockDeviation)) {
		return inputError("job.finish_time_clock_skew")
	}
	return s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		// 完成后空出并发名额，或排进一次重试。
		s.notifyAgents(txCtx, assignmentTopic(identity.TenantId, identity.RuntimeEnvironmentId))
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
