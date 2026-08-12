package protocol

import (
	"encoding/json"
	"time"
)

const (
	Version          = "2"
	MaxAgentSlots    = 1000
	MaxLogChunkBytes = 64 * 1024
)

const (
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusTimedOut  = "timed_out"
	StatusCancelled = "cancelled"

	StreamStdout = "stdout"
	StreamStderr = "stderr"

	CommandCancel = "cancel"
	CommandDrain  = "drain"
	CommandResume = "resume"

	CommandStatusAccepted  = "accepted"
	CommandStatusCompleted = "completed"
	CommandStatusFailed    = "failed"
)

type RegisterRequest struct {
	AgentID       string            `json:"agentId"`
	ExecutorGroup string            `json:"executorGroup"`
	Hostname      string            `json:"hostname"`
	Version       string            `json:"version"`
	OS            string            `json:"os"`
	Arch          string            `json:"arch"`
	Labels        map[string]string `json:"labels,omitempty"`
	Capabilities  []string          `json:"capabilities"`
	TotalSlots    int               `json:"totalSlots"`
}

type RegisterResponse struct {
	Accepted                 bool   `json:"accepted"`
	Message                  string `json:"message,omitempty"`
	HeartbeatIntervalSeconds int    `json:"heartbeatIntervalSeconds,omitempty"`
	LeaseTTLSeconds          int    `json:"leaseTTLSeconds,omitempty"`
	MaxLogChunkBytes         int    `json:"maxLogChunkBytes,omitempty"`
}

type RunningAttempt struct {
	ExecutionID string    `json:"executionId"`
	JobID       string    `json:"jobId"`
	ShardID     string    `json:"shardId,omitempty"`
	AttemptID   string    `json:"attemptId"`
	LeaseToken  string    `json:"leaseToken"`
	StartedAt   time.Time `json:"startedAt"`
	LastLogSeq  uint64    `json:"lastLogSeq,omitempty"`
	HandlerName string    `json:"handlerName"`
}

type HeartbeatRequest struct {
	AgentID        string           `json:"agentId"`
	ExecutorGroup  string           `json:"executorGroup"`
	Draining       bool             `json:"draining"`
	TotalSlots     int              `json:"totalSlots"`
	AvailableSlots int              `json:"availableSlots"`
	Running        []RunningAttempt `json:"running"`
}

type HeartbeatResponse struct {
	Commands []Command `json:"commands,omitempty"`
}

type PullRequest struct {
	AgentID        string   `json:"agentId"`
	ExecutorGroup  string   `json:"executorGroup"`
	AvailableSlots int      `json:"availableSlots"`
	WaitSeconds    int      `json:"waitSeconds"`
	Capabilities   []string `json:"capabilities"`
}

type PullResponse struct {
	Assignments []TaskSpec `json:"assignments"`
	Commands    []Command  `json:"commands,omitempty"`
}

type TaskSpec struct {
	ExecutionID    string          `json:"executionId"`
	JobID          string          `json:"jobId"`
	ShardID        string          `json:"shardId,omitempty"`
	AttemptID      string          `json:"attemptId"`
	AttemptNo      int             `json:"attemptNo"`
	LeaseToken     string          `json:"leaseToken"`
	LeaseExpiresAt time.Time       `json:"leaseExpiresAt"`
	HandlerName    string          `json:"handlerName"`
	Payload        json.RawMessage `json:"payload"`
	TimeoutSeconds int             `json:"timeoutSeconds"`
	DeadlineAt     *time.Time      `json:"deadlineAt,omitempty"`
	IdempotencyKey string          `json:"idempotencyKey"`
	ShardIndex     int             `json:"shardIndex,omitempty"`
	ShardTotal     int             `json:"shardTotal,omitempty"`
}

type StartRequest struct {
	AgentID     string    `json:"agentId"`
	ExecutionID string    `json:"executionId"`
	JobID       string    `json:"jobId"`
	ShardID     string    `json:"shardId,omitempty"`
	AttemptID   string    `json:"attemptId"`
	LeaseToken  string    `json:"leaseToken"`
	StartedAt   time.Time `json:"startedAt"`
}

type LeaseRef struct {
	AttemptID  string `json:"attemptId"`
	LeaseToken string `json:"leaseToken"`
}

type RenewRequest struct {
	AgentID string     `json:"agentId"`
	Items   []LeaseRef `json:"items"`
}

type RenewResult struct {
	AttemptID      string    `json:"attemptId"`
	Accepted       bool      `json:"accepted"`
	LeaseExpiresAt time.Time `json:"leaseExpiresAt"`
	Reason         string    `json:"reason,omitempty"`
}

type RenewResponse struct {
	Items []RenewResult `json:"items"`
}

type LogChunk struct {
	ExecutionID string    `json:"executionId"`
	JobID       string    `json:"jobId"`
	ShardID     string    `json:"shardId,omitempty"`
	AttemptID   string    `json:"attemptId"`
	LeaseToken  string    `json:"leaseToken"`
	Seq         uint64    `json:"seq"`
	Stream      string    `json:"stream"`
	Content     string    `json:"content"`
	CreatedAt   time.Time `json:"createdAt"`
}

type LogsRequest struct {
	AgentID string     `json:"agentId"`
	Chunks  []LogChunk `json:"chunks"`
}

type CompleteRequest struct {
	AgentID         string    `json:"agentId"`
	ExecutionID     string    `json:"executionId"`
	JobID           string    `json:"jobId"`
	ShardID         string    `json:"shardId,omitempty"`
	AttemptID       string    `json:"attemptId"`
	LeaseToken      string    `json:"leaseToken"`
	Status          string    `json:"status"`
	ExitCode        int       `json:"exitCode"`
	Output          string    `json:"output,omitempty"`
	OutputTruncated bool      `json:"outputTruncated,omitempty"`
	Error           string    `json:"error,omitempty"`
	Retryable       bool      `json:"retryable"`
	FinishedAt      time.Time `json:"finishedAt"`
}

type Command struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	AttemptID string `json:"attemptId,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type CommandAckRequest struct {
	AgentID   string `json:"agentId"`
	CommandID string `json:"commandId"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
}
