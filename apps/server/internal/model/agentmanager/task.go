package agentmanager

import "vogo-agent-scriptspec"

type TaskRegisterRequest struct {
	AgentId      string            `json:"agentId"`
	Environment  string            `json:"environment"`
	Hostname     string            `json:"hostname"`
	Version      string            `json:"version"`
	Os           string            `json:"os"`
	Arch         string            `json:"arch"`
	Labels       map[string]string `json:"labels,omitempty"`
	Capabilities []string          `json:"capabilities"`
	Scripts      []scriptspec.Spec `json:"scripts"`
	TotalSlots   int               `json:"totalSlots"`
}

type TaskRegisterResponse struct {
	Accepted                 bool   `json:"accepted"`
	Message                  string `json:"message,omitempty"`
	HeartbeatIntervalSeconds int    `json:"heartbeatIntervalSeconds,omitempty"`
	LeaseTTLSeconds          int    `json:"leaseTTLSeconds,omitempty"`
	MaxLogChunkBytes         int    `json:"maxLogChunkBytes,omitempty"`
}

type TaskRunningAttempt struct {
	ExecutionId string `json:"executionId"`
	JobId       string `json:"jobId"`
	ShardId     string `json:"shardId,omitempty"`
	AttemptId   string `json:"attemptId"`
	LeaseToken  string `json:"leaseToken"`
	StartedAt   string `json:"startedAt"`
	LastLogSeq  uint64 `json:"lastLogSeq,omitempty"`
	HandlerName string `json:"handlerName"`
}

type TaskHeartbeatRequest struct {
	AgentId        string               `json:"agentId"`
	Environment    string               `json:"environment"`
	Draining       bool                 `json:"draining"`
	TotalSlots     int                  `json:"totalSlots"`
	AvailableSlots int                  `json:"availableSlots"`
	Running        []TaskRunningAttempt `json:"running"`
}

type TaskCommand struct {
	Id        string `json:"id"`
	Type      string `json:"type"`
	AttemptId string `json:"attemptId,omitempty"`
	Reason    string `json:"reason,omitempty"`
	// ProfileTypes、Seconds 只用于采集剖析命令：要采的几种剖析和按时长采集的剖析共用的时长（只有快照类时为 0）。
	ProfileTypes []string `json:"profileTypes,omitempty"`
	Seconds      int      `json:"seconds,omitempty"`
}

// ProfileChunk 是 Agent 回传打包的剖析文件（zip）的一片，Data 是 base64；Id 是采集命令的编号（profile:<采集编号>）。
type ProfileChunk struct {
	Id   string `json:"id"`
	Seq  int    `json:"seq"`
	Data string `json:"data"`
}

// ProfileResult 是 Agent 报告的采集结果：completed 时带文件大小和 SHA-256，failed 时带原因。
type ProfileResult struct {
	Id     string `json:"id"`
	Status string `json:"status"`
	Size   int64  `json:"size,omitempty"`
	Sha256 string `json:"sha256,omitempty"`
	Error  string `json:"error,omitempty"`
}

type TaskHeartbeatResponse struct{}

type TaskPollRequest struct {
	AgentId        string   `json:"agentId"`
	Environment    string   `json:"environment"`
	AvailableSlots int      `json:"availableSlots"`
	WaitSeconds    int      `json:"waitSeconds"`
	Capabilities   []string `json:"capabilities"`
}

type TaskAssignment struct {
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

type TaskPollResponse struct {
	Assignments []TaskAssignment `json:"assignments"`
}

type TaskStartRequest struct {
	AgentId     string `json:"agentId"`
	ExecutionId string `json:"executionId"`
	JobId       string `json:"jobId"`
	ShardId     string `json:"shardId,omitempty"`
	AttemptId   string `json:"attemptId"`
	LeaseToken  string `json:"leaseToken"`
	StartedAt   string `json:"startedAt"`
}

type TaskLeaseRef struct {
	AttemptId  string `json:"attemptId"`
	LeaseToken string `json:"leaseToken"`
}

type TaskRenewRequest struct {
	AgentId string         `json:"agentId"`
	Items   []TaskLeaseRef `json:"items"`
}

type TaskRenewResult struct {
	AttemptId      string `json:"attemptId"`
	Accepted       bool   `json:"accepted"`
	LeaseExpiresAt string `json:"leaseExpiresAt"`
	Reason         string `json:"reason,omitempty"`
}

type TaskRenewResponse struct {
	Items []TaskRenewResult `json:"items"`
}

type TaskLogChunk struct {
	ExecutionId string `json:"executionId"`
	JobId       string `json:"jobId"`
	ShardId     string `json:"shardId,omitempty"`
	AttemptId   string `json:"attemptId"`
	LeaseToken  string `json:"leaseToken"`
	Seq         int64  `json:"seq"`
	Stream      string `json:"stream"`
	Content     string `json:"content"`
	CreatedAt   string `json:"createdAt"`
}

type TaskLogsRequest struct {
	AgentId string         `json:"agentId"`
	Chunks  []TaskLogChunk `json:"chunks"`
}

type TaskCompleteRequest struct {
	AgentId         string `json:"agentId"`
	ExecutionId     string `json:"executionId"`
	JobId           string `json:"jobId"`
	ShardId         string `json:"shardId,omitempty"`
	AttemptId       string `json:"attemptId"`
	LeaseToken      string `json:"leaseToken"`
	Status          string `json:"status"`
	ExitCode        int    `json:"exitCode"`
	Output          string `json:"output,omitempty"`
	OutputTruncated bool   `json:"outputTruncated,omitempty"`
	Error           string `json:"error,omitempty"`
	Retryable       bool   `json:"retryable"`
	FinishedAt      string `json:"finishedAt"`
}

type TaskCommandAckRequest struct {
	AgentId   string `json:"agentId"`
	CommandId string `json:"commandId"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
}

type EmptyResponse struct{}
