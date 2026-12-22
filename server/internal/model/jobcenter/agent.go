package jobcenter

import (
	"vogo-agent-scriptspec"

	"encoding/json"
	"vogo/internal/model"
)

type AgentIdentity struct {
	TenantId             string
	AgentRecordId        int64
	MachineId            string
	AgentId              string
	RuntimeEnvironmentId int64
	EnvironmentCode      string
	Status               string
}

type TriggerIdentity struct {
	ManagedAccess *model.OpenAPIAccess
	TokenId       string
	TenantId      string
	JobId         int64
	Status        string
}

type AgentRegisterInput struct {
	AgentId      string
	Environment  string
	Hostname     string
	Version      string
	Os           string
	Arch         string
	Labels       map[string]string
	Capabilities []string
	Scripts      []scriptspec.Spec
	TotalSlots   int
	Ip           string
}

type AgentRegisterOutput struct {
	Accepted                 bool
	Message                  string
	HeartbeatIntervalSeconds int
	LeaseTTLSeconds          int
	MaxLogChunkBytes         int
}

type AgentRunningAttempt struct {
	ExecutionId int64
	JobId       int64
	ShardId     int64
	AttemptId   int64
	LeaseToken  int64
	StartedAt   string
	LastLogSeq  uint64
	HandlerName string
}

type AgentHeartbeatInput struct {
	AgentId        string
	Environment    string
	Draining       bool
	TotalSlots     int
	AvailableSlots int
	Running        []AgentRunningAttempt
}

type AgentCommand struct {
	Id        string
	Type      string
	AttemptId int64
	Reason    string
}

type AgentPollInput struct {
	AgentId        string
	Environment    string
	AvailableSlots int
	WaitSeconds    int
	Capabilities   []string
}

type AgentAssignment struct {
	ExecutionId    int64
	JobId          int64
	ShardId        int64
	AttemptId      int64
	AttemptNo      int
	LeaseToken     int64
	LeaseExpiresAt string
	HandlerName    string
	Payload        json.RawMessage
	TimeoutSeconds int
	DeadlineAt     string
	IdempotencyKey string
	ShardIndex     int
	ShardTotal     int
}

type AgentPollOutput struct {
	Assignments []AgentAssignment
}

type AgentStartInput struct {
	AgentId     string
	ExecutionId int64
	JobId       int64
	ShardId     int64
	AttemptId   int64
	LeaseToken  int64
	StartedAt   string
}

type AgentLeaseRef struct {
	AttemptId  int64
	LeaseToken int64
}

type AgentRenewInput struct {
	AgentId string
	Items   []AgentLeaseRef
}

type AgentRenewResult struct {
	AttemptId      int64
	Accepted       bool
	LeaseExpiresAt string
	Reason         string
}

type AgentRenewOutput struct {
	Items []AgentRenewResult
}

type AgentLogChunk struct {
	ExecutionId int64
	JobId       int64
	ShardId     int64
	AttemptId   int64
	LeaseToken  int64
	Seq         uint64
	Stream      string
	Content     string
	CreatedAt   string
}

type AgentLogsInput struct {
	AgentId string
	Chunks  []AgentLogChunk
}

type AgentCompleteInput struct {
	AgentId         string
	ExecutionId     int64
	JobId           int64
	ShardId         int64
	AttemptId       int64
	LeaseToken      int64
	Status          string
	ExitCode        int
	Output          string
	OutputTruncated bool
	Error           string
	Retryable       bool
	FinishedAt      string
}

type AgentCommandAckInput struct {
	AgentId   string
	CommandId string
	Status    string
	Message   string
}
