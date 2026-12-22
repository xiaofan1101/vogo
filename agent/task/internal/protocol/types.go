// Package protocol 是 Task Agent 在 report、task、log 三条通道上的消息。其余三条通道的消息各种 Agent 都一样，
// 在 vogo-agent-client/protocol。
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"vogo-task-agent/scripts"
)

const (
	MaxAgentSlots            = 1000
	MaxLogChunkBytes         = 64 * 1024
	MaxCompletionOutputBytes = 1024 * 1024
	MaxCompletionErrorBytes  = 64 * 1024
	MaxProcessOutputBytes    = MaxCompletionOutputBytes / 2
	MaxHTTPResponseBytes     = MaxCompletionOutputBytes
	MaxCompletionJSONBytes   = MaxCompletionOutputBytes + MaxCompletionErrorBytes + 32
	// MaxAttemptLogBytes and AttemptLogChunkOverheadBytes mirror the Server's
	// per-attempt log budget: each chunk is charged its content bytes plus a
	// fixed row overhead. The Server drops chunks beyond the budget and records
	// one truncation notice, so the Agent uploads up to the chunk that crosses
	// the budget and stops spooling the rest of that attempt's output.
	MaxAttemptLogBytes           = 10 * 1024 * 1024
	AttemptLogChunkOverheadBytes = 256
)

const (
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusTimedOut  = "timed_out"
	StatusCancelled = "cancelled"

	StreamStdout = "stdout"
	StreamStderr = "stderr"
)

type RegisterRequest struct {
	AgentID      string            `json:"agentId"`
	Environment  string            `json:"environment"`
	Hostname     string            `json:"hostname"`
	Version      string            `json:"version"`
	OS           string            `json:"os"`
	Arch         string            `json:"arch"`
	Labels       map[string]string `json:"labels,omitempty"`
	Capabilities []string          `json:"capabilities"`
	// Scripts 是这个 Agent 可用的内置脚本说明（类型、名称、参数清单和内容摘要），Server 据此让用户选脚本、
	// 校验参数，并只把脚本任务分给有这个脚本的 Agent。
	Scripts    []scripts.Spec `json:"scripts"`
	TotalSlots int            `json:"totalSlots"`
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
	Environment    string           `json:"environment"`
	Draining       bool             `json:"draining"`
	TotalSlots     int              `json:"totalSlots"`
	AvailableSlots int              `json:"availableSlots"`
	Running        []RunningAttempt `json:"running"`
}

type HeartbeatResponse struct{}

type PullRequest struct {
	AgentID        string   `json:"agentId"`
	Environment    string   `json:"environment"`
	AvailableSlots int      `json:"availableSlots"`
	WaitSeconds    int      `json:"waitSeconds"`
	Capabilities   []string `json:"capabilities"`
}

type PullResponse struct {
	Assignments []TaskSpec `json:"assignments"`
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
	AttemptID      string     `json:"attemptId"`
	Accepted       bool       `json:"accepted"`
	LeaseExpiresAt *time.Time `json:"leaseExpiresAt"`
	Reason         string     `json:"reason,omitempty"`
}

func (r *RenewResult) UnmarshalJSON(raw []byte) error {
	type wireResult struct {
		AttemptID      string          `json:"attemptId"`
		Accepted       bool            `json:"accepted"`
		LeaseExpiresAt json.RawMessage `json:"leaseExpiresAt"`
		Reason         string          `json:"reason,omitempty"`
	}
	var wire wireResult
	if err := json.Unmarshal(raw, &wire); err != nil {
		return err
	}
	encodedExpiry := bytes.TrimSpace(wire.LeaseExpiresAt)
	if len(encodedExpiry) == 0 || bytes.Equal(encodedExpiry, []byte("null")) {
		if wire.Accepted {
			return errors.New("accepted renewal is missing lease expiry")
		}
		*r = RenewResult{AttemptID: wire.AttemptID, Accepted: false, Reason: wire.Reason}
		return nil
	}
	var expiryText string
	if err := json.Unmarshal(encodedExpiry, &expiryText); err != nil {
		return fmt.Errorf("decode renewal lease expiry: %w", err)
	}
	if expiryText == "" {
		if wire.Accepted {
			return errors.New("accepted renewal has an empty lease expiry")
		}
		*r = RenewResult{AttemptID: wire.AttemptID, Accepted: false, Reason: wire.Reason}
		return nil
	}
	expiry, err := time.Parse(time.RFC3339Nano, expiryText)
	if err != nil {
		return fmt.Errorf("parse renewal lease expiry: %w", err)
	}
	if wire.Accepted && expiry.IsZero() {
		return errors.New("accepted renewal has a zero lease expiry")
	}
	*r = RenewResult{
		AttemptID: wire.AttemptID, Accepted: wire.Accepted, LeaseExpiresAt: &expiry, Reason: wire.Reason,
	}
	return nil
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
