package agentmanager

type TaskRegisterRequest struct {
	AgentId       string            `json:"agentId"`
	ExecutorGroup string            `json:"executorGroup"`
	Hostname      string            `json:"hostname"`
	Version       string            `json:"version"`
	Os            string            `json:"os"`
	Arch          string            `json:"arch"`
	Labels        map[string]string `json:"labels,omitempty"`
	Capabilities  []string          `json:"capabilities"`
	TotalSlots    int               `json:"totalSlots"`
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
	ExecutorGroup  string               `json:"executorGroup"`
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
}

type TaskHeartbeatResponse struct{}

type TaskPollRequest struct {
	AgentId        string   `json:"agentId"`
	ExecutorGroup  string   `json:"executorGroup"`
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
