package agentmanager

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	agentmodel "vogo/internal/model/agentmanager"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/jobcenter"
)

type TaskProvider struct {
	service *jobcenter.Service
}

func NewTaskProvider(service *jobcenter.Service) *TaskProvider {
	return &TaskProvider{service: service}
}

func (p *TaskProvider) AgentType() string {
	return agentmodel.AgentTypeTask
}

func (p *TaskProvider) Reauthenticate(ctx context.Context, identity agentmodel.Identity) error {
	if p == nil || p.service == nil || strings.TrimSpace(identity.BearerToken) == "" {
		return publicAuthError("agent.credential_invalidated")
	}
	current, err := p.service.AuthenticateAgent(ctx, identity.BearerToken)
	if err != nil {
		return err
	}
	if current.TenantId != identity.TenantId || current.RuntimeEnvironmentId != identity.RuntimeEnvironmentId ||
		current.AgentRecordId != identity.AgentRecordId || current.MachineId != identity.MachineId || current.AgentId != identity.AgentId {
		return publicAuthError("agent.credential_invalidated")
	}
	return nil
}

func (p *TaskProvider) Authenticate(ctx context.Context, bearer, claimedAgentID string) (agentmodel.Identity, error) {
	if p == nil || p.service == nil {
		return agentmodel.Identity{}, gerror.New("task provider is not configured")
	}
	identity, err := p.service.AuthenticateAgent(ctx, bearer)
	if err != nil {
		return agentmodel.Identity{}, err
	}
	if identity.AgentId != strings.TrimSpace(claimedAgentID) {
		return agentmodel.Identity{}, publicAuthError("agent.credential_agent_id_mismatch")
	}
	return agentmodel.Identity{
		TenantId: identity.TenantId, AgentType: agentmodel.AgentTypeTask, MachineId: identity.MachineId, AgentId: identity.AgentId,
		BearerToken: bearer, RuntimeEnvironmentId: identity.RuntimeEnvironmentId, EnvironmentCode: identity.EnvironmentCode,
		AgentRecordId: identity.AgentRecordId, Status: identity.Status,
	}, nil
}

func (p *TaskProvider) OpenControl(identity agentmodel.Identity) ControlSource {
	changed, stopWatching := p.service.WatchAgentCommands(identity.TenantId)
	return &taskControl{service: p.service, identity: identity, changed: changed, stopWatching: stopWatching}
}

// taskControl 是一条 control 连接的命令来源。取消、排空、恢复命令在库里，收到变化通知或过了
// jobcenter.AgentCommandRecheckInterval 才查一次，其间沿用上次查到的；采集命令读的是本节点的缓存，每次都看。
type taskControl struct {
	service      *jobcenter.Service
	identity     agentmodel.Identity
	changed      <-chan struct{}
	stopWatching func()
	commands     []jobmodel.AgentCommand
	// recheckAt 是下次查库的时间；零值表示马上查，查询失败时也清成零值，下个周期重试。
	recheckAt time.Time
}

func (c *taskControl) Pending(ctx context.Context) ([]agentmodel.Outbound, error) {
	select {
	case <-c.changed:
		c.recheckAt = time.Time{}
	default:
	}
	if now := time.Now(); !now.Before(c.recheckAt) {
		c.recheckAt = time.Time{}
		commands, err := c.service.AgentCommands(ctx, taskIdentity(c.identity))
		if err != nil {
			return nil, err
		}
		c.commands, c.recheckAt = commands, now.Add(jobcenter.AgentCommandRecheckInterval)
	}
	return append(commandOutbound(c.commands), profileCommands(ctx, c.identity)...), nil
}

func (c *taskControl) Close() { c.stopWatching() }

func (p *TaskProvider) Handle(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	ctx, err := agentReportContext(ctx, identity.TenantId)
	if err != nil {
		return nil, err
	}
	switch message.Type {
	case agentmodel.MessageRegister:
		return p.register(ctx, identity, message)
	case agentmodel.MessageHeartbeat:
		return p.heartbeat(ctx, identity, message)
	case agentmodel.MessagePoll:
		return p.poll(ctx, identity, message)
	case agentmodel.MessageStart:
		return p.start(ctx, identity, message)
	case agentmodel.MessageRenew:
		return p.renew(ctx, identity, message)
	case agentmodel.MessageLogs:
		return p.logs(ctx, identity, message)
	case agentmodel.MessageComplete:
		return p.complete(ctx, identity, message)
	case agentmodel.MessageCommandAck:
		return p.commandAck(ctx, identity, message)
	case agentmodel.MessageConfigGet:
		return p.configuration(ctx, identity, message)
	case agentmodel.MessageDiagnosticReport:
		return p.diagnostic(ctx, identity, message)
	case agentmodel.MessageProfileChunk:
		return p.profileChunk(ctx, identity, message)
	case agentmodel.MessageProfileFinish:
		return p.profileResult(ctx, identity, message)
	default:
		return nil, publicInputError("agent.task_message_type_unsupported")
	}
}

// agentReportContext 把 Task Agent 的每条消息都当作这个租户的写请求：心跳、领任务、开始、续租、日志、完成、命令回执、诊断上报都写
// 租户数据，拉配置也记下节点用的配置版本。租户维护中（含备份、恢复期间）一律拒绝，网关回给 Agent 可重试的维护报错
// （safeWireError），Agent 保留要报的内容稍后重报，维护结束后写入（2026-12-21 维护人定）。先查一次维护状态，维护中就不做后面的事；
// 返回的上下文按写请求开租户事务，开事务时拿维护写锁、再查一次（tenancy.EnterTenantScopeTx）：查过之后才开始的维护也拦得住，
// 开启维护时也会等进行中的上报写完。
func agentReportContext(ctx context.Context, tenantID string) (context.Context, error) {
	inMaintenance, err := tenancy.InMaintenance(ctx, tenantID)
	if err != nil {
		return ctx, err
	}
	if inMaintenance {
		return ctx, tenancy.MaintenanceError()
	}
	return bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID, WriteRequest: true}), nil
}

func (p *TaskProvider) configuration(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var request agentmodel.ConfigGetRequest
	if err := decodePayload(message.Payload, &request); err != nil {
		return nil, err
	}
	response, err := Default().AgentConfiguration(ctx, identity, request)
	return response, err
}

func (p *TaskProvider) diagnostic(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var report agentmodel.DiagnosticReport
	if err := decodePayload(message.Payload, &report); err != nil {
		return nil, err
	}
	if err := Default().AgentDiagnostic(ctx, identity, report); err != nil {
		return nil, err
	}
	return agentmodel.EmptyResponse{}, nil
}

func (p *TaskProvider) profileChunk(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var chunk agentmodel.ProfileChunk
	if err := decodePayload(message.Payload, &chunk); err != nil {
		return nil, err
	}
	if err := profileChunk(ctx, identity, chunk); err != nil {
		return nil, err
	}
	return agentmodel.EmptyResponse{}, nil
}

func (p *TaskProvider) profileResult(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var result agentmodel.ProfileResult
	if err := decodePayload(message.Payload, &result); err != nil {
		return nil, err
	}
	if err := profileResult(ctx, identity, result); err != nil {
		return nil, err
	}
	return agentmodel.EmptyResponse{}, nil
}

func (p *TaskProvider) register(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var request agentmodel.TaskRegisterRequest
	if err := decodePayload(message.Payload, &request); err != nil {
		return nil, err
	}
	data, err := p.service.AgentRegister(ctx, taskIdentity(identity), jobmodel.AgentRegisterInput{
		AgentId: request.AgentId, Environment: request.Environment, Hostname: request.Hostname, Version: request.Version,
		Os: request.Os, Arch: request.Arch, Labels: request.Labels, Capabilities: request.Capabilities,
		Scripts: request.Scripts, TotalSlots: request.TotalSlots, Ip: message.RemoteHost,
	})
	if err != nil {
		return nil, err
	}
	return agentmodel.TaskRegisterResponse{
		Accepted: data.Accepted, Message: data.Message, HeartbeatIntervalSeconds: data.HeartbeatIntervalSeconds,
		LeaseTTLSeconds: data.LeaseTTLSeconds, MaxLogChunkBytes: data.MaxLogChunkBytes,
	}, nil
}

func (p *TaskProvider) heartbeat(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var request agentmodel.TaskHeartbeatRequest
	if err := decodePayload(message.Payload, &request); err != nil {
		return nil, err
	}
	running := make([]jobmodel.AgentRunningAttempt, 0, len(request.Running))
	for _, item := range request.Running {
		executionID, err := parsePositiveID(item.ExecutionId, "agent.name_execution_id")
		if err != nil {
			return nil, err
		}
		jobID, err := parsePositiveID(item.JobId, "agent.name_job_id")
		if err != nil {
			return nil, err
		}
		shardID, err := parseOptionalID(item.ShardId, "agent.name_shard_id")
		if err != nil {
			return nil, err
		}
		attemptID, err := parsePositiveID(item.AttemptId, "agent.name_attempt_id")
		if err != nil {
			return nil, err
		}
		leaseToken, err := parsePositiveID(item.LeaseToken, "agent.name_lease_token")
		if err != nil {
			return nil, err
		}
		running = append(running, jobmodel.AgentRunningAttempt{
			ExecutionId: executionID, JobId: jobID, ShardId: shardID, AttemptId: attemptID, LeaseToken: leaseToken,
			StartedAt: item.StartedAt, LastLogSeq: item.LastLogSeq, HandlerName: item.HandlerName,
		})
	}
	err := p.service.AgentHeartbeat(ctx, taskIdentity(identity), jobmodel.AgentHeartbeatInput{
		AgentId: request.AgentId, Environment: request.Environment, Draining: request.Draining,
		TotalSlots: request.TotalSlots, AvailableSlots: request.AvailableSlots, Running: running,
	})
	if err != nil {
		return nil, err
	}
	return agentmodel.TaskHeartbeatResponse{}, nil
}

func (p *TaskProvider) poll(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var request agentmodel.TaskPollRequest
	if err := decodePayload(message.Payload, &request); err != nil {
		return nil, err
	}
	data, err := p.service.AgentPoll(ctx, taskIdentity(identity), jobmodel.AgentPollInput{
		AgentId: request.AgentId, Environment: request.Environment, AvailableSlots: request.AvailableSlots,
		WaitSeconds: request.WaitSeconds, Capabilities: request.Capabilities,
	})
	if err != nil {
		return nil, err
	}
	assignments := make([]agentmodel.TaskAssignment, 0, len(data.Assignments))
	for _, item := range data.Assignments {
		payload := make(map[string]any)
		if len(item.Payload) > 0 && string(item.Payload) != "null" {
			if err = json.Unmarshal(item.Payload, &payload); err != nil {
				return nil, err
			}
		}
		assignments = append(assignments, agentmodel.TaskAssignment{
			ExecutionId: strconv.FormatInt(item.ExecutionId, 10), JobId: strconv.FormatInt(item.JobId, 10),
			ShardId: optionalID(item.ShardId), AttemptId: strconv.FormatInt(item.AttemptId, 10), AttemptNo: item.AttemptNo,
			LeaseToken: strconv.FormatInt(item.LeaseToken, 10), LeaseExpiresAt: item.LeaseExpiresAt,
			HandlerName: item.HandlerName, Payload: payload, TimeoutSeconds: item.TimeoutSeconds, DeadlineAt: item.DeadlineAt,
			IdempotencyKey: item.IdempotencyKey, ShardIndex: item.ShardIndex, ShardTotal: item.ShardTotal,
		})
	}
	return agentmodel.TaskPollResponse{Assignments: assignments}, nil
}

func (p *TaskProvider) start(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var request agentmodel.TaskStartRequest
	if err := decodePayload(message.Payload, &request); err != nil {
		return nil, err
	}
	input, err := toStartInput(request)
	if err != nil {
		return nil, err
	}
	if err = p.service.AgentStart(ctx, taskIdentity(identity), input); err != nil {
		return nil, err
	}
	return agentmodel.EmptyResponse{}, nil
}

func (p *TaskProvider) renew(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var request agentmodel.TaskRenewRequest
	if err := decodePayload(message.Payload, &request); err != nil {
		return nil, err
	}
	items := make([]jobmodel.AgentLeaseRef, 0, len(request.Items))
	for _, item := range request.Items {
		attemptID, err := parsePositiveID(item.AttemptId, "agent.name_attempt_id")
		if err != nil {
			return nil, err
		}
		leaseToken, err := parsePositiveID(item.LeaseToken, "agent.name_lease_token")
		if err != nil {
			return nil, err
		}
		items = append(items, jobmodel.AgentLeaseRef{AttemptId: attemptID, LeaseToken: leaseToken})
	}
	data, err := p.service.AgentRenew(ctx, taskIdentity(identity), jobmodel.AgentRenewInput{AgentId: request.AgentId, Items: items})
	if err != nil {
		return nil, err
	}
	results := make([]agentmodel.TaskRenewResult, 0, len(data.Items))
	for _, item := range data.Items {
		results = append(results, agentmodel.TaskRenewResult{
			AttemptId: strconv.FormatInt(item.AttemptId, 10), Accepted: item.Accepted,
			LeaseExpiresAt: item.LeaseExpiresAt, Reason: item.Reason,
		})
	}
	return agentmodel.TaskRenewResponse{Items: results}, nil
}

func (p *TaskProvider) logs(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var request agentmodel.TaskLogsRequest
	if err := decodePayload(message.Payload, &request); err != nil {
		return nil, err
	}
	chunks := make([]jobmodel.AgentLogChunk, 0, len(request.Chunks))
	for _, item := range request.Chunks {
		chunk, err := toLogChunk(item)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, chunk)
	}
	if err := p.service.AgentLogs(ctx, taskIdentity(identity), jobmodel.AgentLogsInput{AgentId: request.AgentId, Chunks: chunks}); err != nil {
		return nil, err
	}
	return agentmodel.EmptyResponse{}, nil
}

func (p *TaskProvider) complete(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var request agentmodel.TaskCompleteRequest
	if err := decodePayload(message.Payload, &request); err != nil {
		return nil, err
	}
	input, err := toCompleteInput(request)
	if err != nil {
		return nil, err
	}
	if err = p.service.AgentComplete(ctx, taskIdentity(identity), input); err != nil {
		return nil, err
	}
	return agentmodel.EmptyResponse{}, nil
}

func (p *TaskProvider) commandAck(ctx context.Context, identity agentmodel.Identity, message Message) (any, error) {
	var request agentmodel.TaskCommandAckRequest
	if err := decodePayload(message.Payload, &request); err != nil {
		return nil, err
	}
	if id, isProfile := parseProfileCommandID(request.CommandId); isProfile {
		if err := profileAck(ctx, identity, id, request); err != nil {
			return nil, err
		}
		return agentmodel.EmptyResponse{}, nil
	}
	if err := p.service.AgentCommandAck(ctx, taskIdentity(identity), jobmodel.AgentCommandAckInput{
		AgentId: request.AgentId, CommandId: request.CommandId, Status: request.Status, Message: request.Message,
	}); err != nil {
		return nil, err
	}
	return agentmodel.EmptyResponse{}, nil
}

func decodePayload(payload json.RawMessage, target any) error {
	if len(bytes.TrimSpace(payload)) == 0 {
		return publicInputError("agent.payload_required")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return publicInputWrap("agent.payload_invalid", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			err = errors.New("multiple JSON objects")
		}
		return publicInputWrap("agent.payload_multiple_objects", err)
	}
	return nil
}

func marshalPayload(payload any) (json.RawMessage, error) {
	encoded, err := json.Marshal(payload)
	return json.RawMessage(encoded), err
}

func taskIdentity(identity agentmodel.Identity) jobmodel.AgentIdentity {
	return jobmodel.AgentIdentity{
		TenantId: identity.TenantId, AgentRecordId: identity.AgentRecordId, AgentId: identity.AgentId,
		RuntimeEnvironmentId: identity.RuntimeEnvironmentId, EnvironmentCode: identity.EnvironmentCode, Status: identity.Status,
	}
}

// parsePositiveID 解析正整数 ID；nameKey 是 ID 名称的编码（如 agent.name_execution_id）。
func parsePositiveID(value, nameKey string) (int64, error) {
	params := i18n.Params{"name": i18n.M(nameKey)}
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, publicInputWrap("agent.id_invalid", err, params)
	}
	if parsed <= 0 {
		return 0, publicInputError("agent.id_invalid", params)
	}
	return parsed, nil
}

func parseOptionalID(value, nameKey string) (int64, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	return parsePositiveID(value, nameKey)
}

func optionalID(value int64) string {
	if value <= 0 {
		return ""
	}
	return strconv.FormatInt(value, 10)
}

func toStartInput(request agentmodel.TaskStartRequest) (jobmodel.AgentStartInput, error) {
	executionID, err := parsePositiveID(request.ExecutionId, "agent.name_execution_id")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	jobID, err := parsePositiveID(request.JobId, "agent.name_job_id")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	shardID, err := parseOptionalID(request.ShardId, "agent.name_shard_id")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	attemptID, err := parsePositiveID(request.AttemptId, "agent.name_attempt_id")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	leaseToken, err := parsePositiveID(request.LeaseToken, "agent.name_lease_token")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	return jobmodel.AgentStartInput{
		AgentId: request.AgentId, ExecutionId: executionID, JobId: jobID, ShardId: shardID,
		AttemptId: attemptID, LeaseToken: leaseToken, StartedAt: request.StartedAt,
	}, nil
}

func toLogChunk(request agentmodel.TaskLogChunk) (jobmodel.AgentLogChunk, error) {
	if request.Seq <= 0 {
		return jobmodel.AgentLogChunk{}, publicInputError("agent.log_sequence_invalid")
	}
	executionID, err := parsePositiveID(request.ExecutionId, "agent.name_execution_id")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	jobID, err := parsePositiveID(request.JobId, "agent.name_job_id")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	shardID, err := parseOptionalID(request.ShardId, "agent.name_shard_id")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	attemptID, err := parsePositiveID(request.AttemptId, "agent.name_attempt_id")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	leaseToken, err := parsePositiveID(request.LeaseToken, "agent.name_lease_token")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	return jobmodel.AgentLogChunk{
		ExecutionId: executionID, JobId: jobID, ShardId: shardID, AttemptId: attemptID, LeaseToken: leaseToken,
		Seq: uint64(request.Seq), Stream: request.Stream, Content: request.Content, CreatedAt: request.CreatedAt,
	}, nil
}

func toCompleteInput(request agentmodel.TaskCompleteRequest) (jobmodel.AgentCompleteInput, error) {
	executionID, err := parsePositiveID(request.ExecutionId, "agent.name_execution_id")
	if err != nil {
		return jobmodel.AgentCompleteInput{}, err
	}
	jobID, err := parsePositiveID(request.JobId, "agent.name_job_id")
	if err != nil {
		return jobmodel.AgentCompleteInput{}, err
	}
	shardID, err := parseOptionalID(request.ShardId, "agent.name_shard_id")
	if err != nil {
		return jobmodel.AgentCompleteInput{}, err
	}
	attemptID, err := parsePositiveID(request.AttemptId, "agent.name_attempt_id")
	if err != nil {
		return jobmodel.AgentCompleteInput{}, err
	}
	leaseToken, err := parsePositiveID(request.LeaseToken, "agent.name_lease_token")
	if err != nil {
		return jobmodel.AgentCompleteInput{}, err
	}
	return jobmodel.AgentCompleteInput{
		AgentId: request.AgentId, ExecutionId: executionID, JobId: jobID, ShardId: shardID,
		AttemptId: attemptID, LeaseToken: leaseToken, Status: request.Status, ExitCode: request.ExitCode,
		Output: request.Output, OutputTruncated: request.OutputTruncated, Error: request.Error,
		Retryable: request.Retryable, FinishedAt: request.FinishedAt,
	}, nil
}

func commandOutbound(commands []jobmodel.AgentCommand) []agentmodel.Outbound {
	result := make([]agentmodel.Outbound, 0, len(commands))
	for _, command := range commands {
		result = append(result, agentmodel.Outbound{
			Channel: agentmodel.ChannelControl, Type: agentmodel.MessageCommand, Key: command.Id,
			Payload: agentmodel.TaskCommand{
				Id: command.Id, Type: command.Type, AttemptId: optionalID(command.AttemptId), Reason: command.Reason,
			},
		})
	}
	return result
}
