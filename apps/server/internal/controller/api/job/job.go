package job

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/api/job/v1"
	"vogo/internal/consts"
	jobmodel "vogo/internal/model/jobcenter"
	jobcenterService "vogo/internal/service/jobcenter"
)

var Job = cJob{}

type cJob struct{}

func (c *cJob) AgentRegister(ctx context.Context, req *v1.AgentRegisterReq) (*v1.AgentRegisterRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredAgentRequest(ctx)
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateAgent(ctx, bearer)
	if err != nil {
		return nil, err
	}
	data, err := service.AgentRegister(ctx, identity, jobmodel.AgentRegisterInput{
		AgentId: req.AgentId, ExecutorGroup: req.ExecutorGroup, Hostname: req.Hostname, Version: req.Version, Os: req.Os, Arch: req.Arch,
		Labels: req.Labels, Capabilities: req.Capabilities, TotalSlots: req.TotalSlots, Ip: ghttp.RequestFromCtx(ctx).GetClientIp(),
	})
	if err != nil {
		return nil, err
	}
	return &v1.AgentRegisterRes{
		Accepted: data.Accepted, Message: data.Message, HeartbeatIntervalSeconds: data.HeartbeatIntervalSeconds,
		LeaseTTLSeconds: data.LeaseTTLSeconds, MaxLogChunkBytes: data.MaxLogChunkBytes,
	}, nil
}

func (c *cJob) AgentHeartbeat(ctx context.Context, req *v1.AgentHeartbeatReq) (*v1.AgentHeartbeatRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredAgentRequest(ctx)
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateAgent(ctx, bearer)
	if err != nil {
		return nil, err
	}
	running, err := toModelRunningAttempts(req.Running)
	if err != nil {
		return nil, err
	}
	commands, err := service.AgentHeartbeat(ctx, identity, jobmodel.AgentHeartbeatInput{AgentId: req.AgentId, ExecutorGroup: req.ExecutorGroup,
		Draining: req.Draining, TotalSlots: req.TotalSlots, AvailableSlots: req.AvailableSlots, Running: running})
	if err != nil {
		return nil, err
	}
	return &v1.AgentHeartbeatRes{Commands: toAPICommands(commands)}, nil
}

func (c *cJob) AgentPoll(ctx context.Context, req *v1.AgentPollReq) (*v1.AgentPollRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredAgentRequest(ctx)
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateAgent(ctx, bearer)
	if err != nil {
		return nil, err
	}
	data, err := service.AgentPoll(ctx, identity, jobmodel.AgentPollInput{AgentId: req.AgentId, ExecutorGroup: req.ExecutorGroup,
		AvailableSlots: req.AvailableSlots, WaitSeconds: req.WaitSeconds, Capabilities: req.Capabilities})
	if err != nil {
		return nil, err
	}
	assignments := make([]v1.AgentAssignment, 0, len(data.Assignments))
	for _, assignment := range data.Assignments {
		mapped, err := toAPIAssignment(assignment)
		if err != nil {
			return nil, err
		}
		assignments = append(assignments, mapped)
	}
	return &v1.AgentPollRes{Assignments: assignments, Commands: toAPICommands(data.Commands)}, nil
}

func (c *cJob) AgentStart(ctx context.Context, req *v1.AgentStartReq) (*v1.AgentStartRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredAgentRequest(ctx)
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateAgent(ctx, bearer)
	if err != nil {
		return nil, err
	}
	input, err := toModelAgentStart(req)
	if err != nil {
		return nil, err
	}
	err = service.AgentStart(ctx, identity, input)
	return &v1.AgentStartRes{}, err
}

func (c *cJob) AgentRenew(ctx context.Context, req *v1.AgentRenewReq) (*v1.AgentRenewRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredAgentRequest(ctx)
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateAgent(ctx, bearer)
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.AgentLeaseRef, 0, len(req.Items))
	for _, item := range req.Items {
		attemptID, err := parsePositiveID(item.AttemptId, "执行尝试 ID")
		if err != nil {
			return nil, err
		}
		leaseToken, err := parsePositiveID(item.LeaseToken, "租约令牌")
		if err != nil {
			return nil, err
		}
		items = append(items, jobmodel.AgentLeaseRef{AttemptId: attemptID, LeaseToken: leaseToken})
	}
	data, err := service.AgentRenew(ctx, identity, jobmodel.AgentRenewInput{AgentId: req.AgentId, Items: items})
	if err != nil {
		return nil, err
	}
	results := make([]v1.AgentRenewResult, 0, len(data.Items))
	for _, item := range data.Items {
		results = append(results, v1.AgentRenewResult{AttemptId: strconv.FormatInt(item.AttemptId, 10), Accepted: item.Accepted, LeaseExpiresAt: item.LeaseExpiresAt, Reason: item.Reason})
	}
	return &v1.AgentRenewRes{Items: results}, nil
}

func (c *cJob) AgentLogs(ctx context.Context, req *v1.AgentLogsReq) (*v1.AgentLogsRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredAgentRequest(ctx)
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateAgent(ctx, bearer)
	if err != nil {
		return nil, err
	}
	chunks := make([]jobmodel.AgentLogChunk, 0, len(req.Chunks))
	for _, chunk := range req.Chunks {
		modelChunk, err := toModelLogChunk(chunk)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, modelChunk)
	}
	err = service.AgentLogs(ctx, identity, jobmodel.AgentLogsInput{AgentId: req.AgentId, Chunks: chunks})
	return &v1.AgentLogsRes{}, err
}

func (c *cJob) AgentComplete(ctx context.Context, req *v1.AgentCompleteReq) (*v1.AgentCompleteRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredAgentRequest(ctx)
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateAgent(ctx, bearer)
	if err != nil {
		return nil, err
	}
	executionID, err := parsePositiveID(req.ExecutionId, "执行记录 ID")
	if err != nil {
		return nil, err
	}
	jobID, err := parsePositiveID(req.JobId, "任务 ID")
	if err != nil {
		return nil, err
	}
	shardID, err := parseOptionalID(req.ShardId, "分片 ID")
	if err != nil {
		return nil, err
	}
	attemptID, err := parsePositiveID(req.AttemptId, "执行尝试 ID")
	if err != nil {
		return nil, err
	}
	leaseToken, err := parsePositiveID(req.LeaseToken, "租约令牌")
	if err != nil {
		return nil, err
	}
	err = service.AgentComplete(ctx, identity, jobmodel.AgentCompleteInput{AgentId: req.AgentId, ExecutionId: executionID, JobId: jobID, ShardId: shardID,
		AttemptId: attemptID, LeaseToken: leaseToken, Status: req.Status, ExitCode: req.ExitCode, Output: req.Output, OutputTruncated: req.OutputTruncated,
		Error: req.Error, Retryable: req.Retryable, FinishedAt: req.FinishedAt})
	return &v1.AgentCompleteRes{}, err
}

func (c *cJob) AgentCommand(ctx context.Context, req *v1.AgentCommandReq) (*v1.AgentCommandRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredAgentRequest(ctx)
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateAgent(ctx, bearer)
	if err != nil {
		return nil, err
	}
	err = service.AgentCommandAck(ctx, identity, jobmodel.AgentCommandAckInput{AgentId: req.AgentId, CommandId: req.CommandId, Status: req.Status, Message: req.Message})
	return &v1.AgentCommandRes{}, err
}

func (c *cJob) Trigger(ctx context.Context, req *v1.TriggerReq) (*v1.TriggerRes, error) {
	service := jobcenterService.JobCenter()
	bearer, err := requiredBearerToken(ghttp.RequestFromCtx(ctx))
	if err != nil {
		return nil, err
	}
	identity, err := service.AuthenticateTrigger(ctx, bearer)
	if err != nil {
		return nil, err
	}
	data, err := service.TriggerAPI(ctx, identity, req.RequestId, req.Params)
	if err != nil {
		return nil, err
	}
	return &v1.TriggerRes{ExecutionId: data.ExecutionId, Accepted: true}, nil
}

func bearerToken(r *ghttp.Request) string {
	if r == nil {
		return ""
	}
	return parseBearerToken(r.GetHeader("Authorization"))
}

func parseBearerToken(authorization string) string {
	parts := strings.Fields(strings.TrimSpace(authorization))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

func requiredBearerToken(r *ghttp.Request) (string, error) {
	token := bearerToken(r)
	if token == "" {
		return "", publicAuthError("Authorization Bearer 凭证缺失或格式错误")
	}
	return token, nil
}

func requiredAgentRequest(ctx context.Context) (string, error) {
	request := ghttp.RequestFromCtx(ctx)
	if request == nil {
		return "", publicInputError("Agent 协议版本缺失，请升级 Agent")
	}
	if err := validateAgentProtocolVersion(request.GetHeader("X-Agent-Protocol-Version")); err != nil {
		return "", err
	}
	return requiredBearerToken(request)
}

func validateAgentProtocolVersion(version string) error {
	if version != v1.AgentProtocolVersion {
		return publicInputError("Agent 协议版本不兼容，请升级 Agent 至协议版本 " + v1.AgentProtocolVersion)
	}
	return nil
}

func parsePositiveID(value, name string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, publicInputError(name + " 无效")
	}
	return parsed, nil
}

func publicAuthError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), message)
}

func publicInputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func parseOptionalID(value, name string) (int64, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	return parsePositiveID(value, name)
}

func optionalID(value int64) string {
	if value <= 0 {
		return ""
	}
	return strconv.FormatInt(value, 10)
}

func toModelRunningAttempts(items []v1.AgentRunningAttempt) ([]jobmodel.AgentRunningAttempt, error) {
	result := make([]jobmodel.AgentRunningAttempt, 0, len(items))
	for _, item := range items {
		executionID, err := parsePositiveID(item.ExecutionId, "执行记录 ID")
		if err != nil {
			return nil, err
		}
		jobID, err := parsePositiveID(item.JobId, "任务 ID")
		if err != nil {
			return nil, err
		}
		shardID, err := parseOptionalID(item.ShardId, "分片 ID")
		if err != nil {
			return nil, err
		}
		attemptID, err := parsePositiveID(item.AttemptId, "执行尝试 ID")
		if err != nil {
			return nil, err
		}
		leaseToken, err := parsePositiveID(item.LeaseToken, "租约令牌")
		if err != nil {
			return nil, err
		}
		result = append(result, jobmodel.AgentRunningAttempt{ExecutionId: executionID, JobId: jobID, ShardId: shardID, AttemptId: attemptID,
			LeaseToken: leaseToken, StartedAt: item.StartedAt, LastLogSeq: item.LastLogSeq, HandlerName: item.HandlerName})
	}
	return result, nil
}

func toModelAgentStart(req *v1.AgentStartReq) (jobmodel.AgentStartInput, error) {
	executionID, err := parsePositiveID(req.ExecutionId, "执行记录 ID")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	jobID, err := parsePositiveID(req.JobId, "任务 ID")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	shardID, err := parseOptionalID(req.ShardId, "分片 ID")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	attemptID, err := parsePositiveID(req.AttemptId, "执行尝试 ID")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	leaseToken, err := parsePositiveID(req.LeaseToken, "租约令牌")
	if err != nil {
		return jobmodel.AgentStartInput{}, err
	}
	return jobmodel.AgentStartInput{AgentId: req.AgentId, ExecutionId: executionID, JobId: jobID, ShardId: shardID, AttemptId: attemptID, LeaseToken: leaseToken, StartedAt: req.StartedAt}, nil
}

func toModelLogChunk(item v1.AgentLogChunk) (jobmodel.AgentLogChunk, error) {
	if item.Seq <= 0 {
		return jobmodel.AgentLogChunk{}, publicInputError("日志序号无效")
	}
	executionID, err := parsePositiveID(item.ExecutionId, "执行记录 ID")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	jobID, err := parsePositiveID(item.JobId, "任务 ID")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	shardID, err := parseOptionalID(item.ShardId, "分片 ID")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	attemptID, err := parsePositiveID(item.AttemptId, "执行尝试 ID")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	leaseToken, err := parsePositiveID(item.LeaseToken, "租约令牌")
	if err != nil {
		return jobmodel.AgentLogChunk{}, err
	}
	return jobmodel.AgentLogChunk{ExecutionId: executionID, JobId: jobID, ShardId: shardID, AttemptId: attemptID, LeaseToken: leaseToken,
		Seq: uint64(item.Seq), Stream: item.Stream, Content: item.Content, CreatedAt: item.CreatedAt}, nil
}

func toAPICommands(items []jobmodel.AgentCommand) []v1.AgentCommand {
	result := make([]v1.AgentCommand, 0, len(items))
	for _, item := range items {
		result = append(result, v1.AgentCommand{Id: item.Id, Type: item.Type, AttemptId: optionalID(item.AttemptId), Reason: item.Reason})
	}
	return result
}

func toAPIAssignment(assignment jobmodel.AgentAssignment) (v1.AgentAssignment, error) {
	payload, err := decodePayload(assignment.Payload)
	if err != nil {
		return v1.AgentAssignment{}, err
	}
	return v1.AgentAssignment{
		ExecutionId: strconv.FormatInt(assignment.ExecutionId, 10),
		JobId:       strconv.FormatInt(assignment.JobId, 10),
		ShardId:     optionalID(assignment.ShardId),
		AttemptId:   strconv.FormatInt(assignment.AttemptId, 10),
		AttemptNo:   assignment.AttemptNo,
		LeaseToken:  strconv.FormatInt(assignment.LeaseToken, 10),

		LeaseExpiresAt: assignment.LeaseExpiresAt,
		HandlerName:    assignment.HandlerName,
		Payload:        payload,
		TimeoutSeconds: assignment.TimeoutSeconds,
		DeadlineAt:     assignment.DeadlineAt,
		IdempotencyKey: assignment.IdempotencyKey,
		ShardIndex:     assignment.ShardIndex,
		ShardTotal:     assignment.ShardTotal,
	}, nil
}

func decodePayload(raw json.RawMessage) (map[string]any, error) {
	result := make(map[string]any)
	if len(raw) == 0 || string(raw) == "null" {
		return result, nil
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}
