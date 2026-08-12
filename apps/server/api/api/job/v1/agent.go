package v1

import "github.com/gogf/gf/v2/frame/g"

const AgentProtocolVersion = "2"

type AgentRegisterReq struct {
	g.Meta        `path:"/job/v1/agent/register" method:"post" tags:"任务执行器 Agent" summary:"注册 Agent"`
	AgentId       string            `json:"agentId" v:"required|length:1,128#Agent 标识不能为空|Agent 标识不能超过128个字符"`
	ExecutorGroup string            `json:"executorGroup" v:"required|length:1,64#执行器组不能为空|执行器组不能超过64个字符"`
	Hostname      string            `json:"hostname" v:"required|length:1,255#主机名不能为空|主机名不能超过255个字符"`
	Version       string            `json:"version" v:"required|length:1,32#Agent 版本不能为空|Agent 版本不能超过32个字符"`
	Os            string            `json:"os" v:"length:0,32#操作系统不能超过32个字符"`
	Arch          string            `json:"arch" v:"length:0,32#架构不能超过32个字符"`
	Labels        map[string]string `json:"labels,omitempty"`
	Capabilities  []string          `json:"capabilities" v:"required#执行能力不能为空"`
	TotalSlots    int               `json:"totalSlots" d:"1" v:"min:1|max:1000"`
}

type AgentRegisterRes struct {
	Accepted                 bool   `json:"accepted"`
	Message                  string `json:"message,omitempty"`
	HeartbeatIntervalSeconds int    `json:"heartbeatIntervalSeconds,omitempty"`
	LeaseTTLSeconds          int    `json:"leaseTTLSeconds,omitempty"`
	MaxLogChunkBytes         int    `json:"maxLogChunkBytes,omitempty"`
}

type AgentRunningAttempt struct {
	ExecutionId string `json:"executionId" v:"required|length:1,20"`
	JobId       string `json:"jobId" v:"required|length:1,20"`
	ShardId     string `json:"shardId,omitempty" v:"length:0,20"`
	AttemptId   string `json:"attemptId" v:"required|length:1,20"`
	LeaseToken  string `json:"leaseToken" v:"required|length:1,20"`
	StartedAt   string `json:"startedAt" v:"required|length:1,64"`
	LastLogSeq  uint64 `json:"lastLogSeq,omitempty" v:"max:9223372036854775807"`
	HandlerName string `json:"handlerName" v:"required|length:1,128"`
}

type AgentHeartbeatReq struct {
	g.Meta         `path:"/job/v1/agent/heartbeat" method:"post" tags:"任务执行器 Agent" summary:"Agent 心跳"`
	AgentId        string                `json:"agentId" v:"required|length:1,128#Agent 标识不能为空|Agent 标识不能超过128个字符"`
	ExecutorGroup  string                `json:"executorGroup" v:"required|length:1,64#执行器组不能为空|执行器组不能超过64个字符"`
	Draining       bool                  `json:"draining"`
	TotalSlots     int                   `json:"totalSlots" v:"min:1|max:1000"`
	AvailableSlots int                   `json:"availableSlots" v:"min:0|max:1000"`
	Running        []AgentRunningAttempt `json:"running"`
}

type AgentCommand struct {
	Id        string `json:"id"`
	Type      string `json:"type"`
	AttemptId string `json:"attemptId,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type AgentHeartbeatRes struct {
	Commands []AgentCommand `json:"commands,omitempty"`
}

type AgentPollReq struct {
	g.Meta         `path:"/job/v1/agent/poll" method:"post" tags:"任务执行器 Agent" summary:"长轮询任务分配与命令"`
	AgentId        string   `json:"agentId" v:"required|length:1,128#Agent 标识不能为空|Agent 标识不能超过128个字符"`
	ExecutorGroup  string   `json:"executorGroup" v:"required|length:1,64#执行器组不能为空|执行器组不能超过64个字符"`
	AvailableSlots int      `json:"availableSlots" v:"min:0|max:1000"`
	WaitSeconds    int      `json:"waitSeconds" d:"30" v:"min:1|max:60"`
	Capabilities   []string `json:"capabilities" v:"required#执行能力不能为空"`
}

type AgentAssignment struct {
	ExecutionId    string         `json:"executionId"`
	JobId          string         `json:"jobId"`
	ShardId        string         `json:"shardId,omitempty"`
	AttemptId      string         `json:"attemptId"`
	AttemptNo      int            `json:"attemptNo"`
	LeaseToken     string         `json:"leaseToken"`
	LeaseExpiresAt string         `json:"leaseExpiresAt"`
	HandlerName    string         `json:"handlerName"`
	Payload        map[string]any `json:"payload"`
	TimeoutSeconds int            `json:"timeoutSeconds"`
	DeadlineAt     string         `json:"deadlineAt,omitempty"`
	IdempotencyKey string         `json:"idempotencyKey"`
	ShardIndex     int            `json:"shardIndex,omitempty"`
	ShardTotal     int            `json:"shardTotal,omitempty"`
}

type AgentPollRes struct {
	Assignments []AgentAssignment `json:"assignments"`
	Commands    []AgentCommand    `json:"commands,omitempty"`
}

type AgentStartReq struct {
	g.Meta      `path:"/job/v1/agent/start" method:"post" tags:"任务执行器 Agent" summary:"确认任务开始"`
	AgentId     string `json:"agentId" v:"required|length:1,128#Agent 标识不能为空|Agent 标识不能超过128个字符"`
	ExecutionId string `json:"executionId" v:"required#执行记录 ID 不能为空"`
	JobId       string `json:"jobId" v:"required#任务 ID 不能为空"`
	ShardId     string `json:"shardId,omitempty"`
	AttemptId   string `json:"attemptId" v:"required#执行尝试 ID 不能为空"`
	LeaseToken  string `json:"leaseToken" v:"required#租约令牌不能为空"`
	StartedAt   string `json:"startedAt"`
}

type AgentStartRes = EmptyRes

type AgentLeaseRef struct {
	AttemptId  string `json:"attemptId" v:"required#执行尝试 ID 不能为空"`
	LeaseToken string `json:"leaseToken" v:"required#租约令牌不能为空"`
}

type AgentRenewReq struct {
	g.Meta  `path:"/job/v1/agent/renew" method:"post" tags:"任务执行器 Agent" summary:"批量续租执行尝试"`
	AgentId string          `json:"agentId" v:"required|length:1,128#Agent 标识不能为空|Agent 标识不能超过128个字符"`
	Items   []AgentLeaseRef `json:"items" v:"required#租约不能为空"`
}

type AgentRenewResult struct {
	AttemptId      string `json:"attemptId"`
	Accepted       bool   `json:"accepted"`
	LeaseExpiresAt string `json:"leaseExpiresAt"`
	Reason         string `json:"reason,omitempty"`
}

type AgentRenewRes struct {
	Items []AgentRenewResult `json:"items"`
}

type AgentLogChunk struct {
	ExecutionId string `json:"executionId" v:"required#执行记录 ID 不能为空"`
	JobId       string `json:"jobId" v:"required#任务 ID 不能为空"`
	ShardId     string `json:"shardId,omitempty"`
	AttemptId   string `json:"attemptId" v:"required#执行尝试 ID 不能为空"`
	LeaseToken  string `json:"leaseToken" v:"required#租约令牌不能为空"`
	Seq         int64  `json:"seq" v:"min:1#日志序号必须从1开始"`
	Stream      string `json:"stream" v:"required|in:stdout,stderr#日志流不能为空|日志流不合法"`
	Content     string `json:"content" v:"required|length:1,65536#日志内容不能为空|单个日志块不能超过64KB"`
	CreatedAt   string `json:"createdAt"`
}

type AgentLogsReq struct {
	g.Meta  `path:"/job/v1/agent/logs" method:"post" tags:"任务执行器 Agent" summary:"批量追加执行日志"`
	AgentId string          `json:"agentId" v:"required|length:1,128#Agent 标识不能为空|Agent 标识不能超过128个字符"`
	Chunks  []AgentLogChunk `json:"chunks" v:"required#日志块不能为空"`
}

type AgentLogsRes = EmptyRes

type AgentCompleteReq struct {
	g.Meta          `path:"/job/v1/agent/complete" method:"post" tags:"任务执行器 Agent" summary:"完成执行尝试"`
	AgentId         string `json:"agentId" v:"required|length:1,128#Agent 标识不能为空|Agent 标识不能超过128个字符"`
	ExecutionId     string `json:"executionId" v:"required#执行记录 ID 不能为空"`
	JobId           string `json:"jobId" v:"required#任务 ID 不能为空"`
	ShardId         string `json:"shardId,omitempty"`
	AttemptId       string `json:"attemptId" v:"required#执行尝试 ID 不能为空"`
	LeaseToken      string `json:"leaseToken" v:"required#租约令牌不能为空"`
	Status          string `json:"status" v:"required|in:succeeded,failed,timed_out,cancelled#完成状态不能为空|完成状态不合法"`
	ExitCode        int    `json:"exitCode"`
	Output          string `json:"output,omitempty" v:"length:0,1048576#任务输出不能超过1048576个字符"`
	OutputTruncated bool   `json:"outputTruncated,omitempty"`
	Error           string `json:"error,omitempty" v:"length:0,65536#任务错误信息不能超过65536个字符"`
	Retryable       bool   `json:"retryable"`
	FinishedAt      string `json:"finishedAt"`
}

type AgentCompleteRes = EmptyRes

type AgentCommandReq struct {
	g.Meta    `path:"/job/v1/agent/command" method:"post" tags:"任务执行器 Agent" summary:"确认 Agent 命令"`
	AgentId   string `json:"agentId" v:"required|length:1,128#Agent 标识不能为空|Agent 标识不能超过128个字符"`
	CommandId string `json:"commandId" v:"required|length:1,128#命令 ID 不能为空|命令 ID 不能超过128个字符"`
	Status    string `json:"status" v:"required|in:accepted,completed,failed#命令状态不能为空|命令状态不合法"`
	Message   string `json:"message,omitempty" v:"length:0,1024#命令消息不能超过1024个字符"`
}

type AgentCommandRes = EmptyRes
