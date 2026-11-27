// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobExecutionAttempt is the golang structure for table job_execution_attempt.
type JobExecutionAttempt struct {
	Id              int64       `json:"id"                orm:"id"                description:""`
	TenantId        string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	ExecutionId     int64       `json:"execution_id"      orm:"execution_id"      description:""`
	ShardId         int64       `json:"shard_id"          orm:"shard_id"          description:""`
	AttemptNo       int         `json:"attempt_no"        orm:"attempt_no"        description:""`
	AgentId         int64       `json:"agent_id"          orm:"agent_id"          description:""`
	RetryOf         int64       `json:"retry_of"          orm:"retry_of"          description:""`
	Status          string      `json:"status"            orm:"status"            description:""`
	AvailableAt     *gtime.Time `json:"available_at"      orm:"available_at"      description:""`
	LeaseToken      int64       `json:"lease_token"       orm:"lease_token"       description:"数据库单调递增 fencing token；Agent 协议以 opaque string 传输"`
	LeaseExpiresAt  *gtime.Time `json:"lease_expires_at"  orm:"lease_expires_at"  description:""`
	DispatchedAt    *gtime.Time `json:"dispatched_at"     orm:"dispatched_at"     description:""`
	AcknowledgedAt  *gtime.Time `json:"acknowledged_at"   orm:"acknowledged_at"   description:""`
	StartedAt       *gtime.Time `json:"started_at"        orm:"started_at"        description:""`
	LastHeartbeatAt *gtime.Time `json:"last_heartbeat_at" orm:"last_heartbeat_at" description:""`
	FinishedAt      *gtime.Time `json:"finished_at"       orm:"finished_at"       description:""`
	ExitCode        int         `json:"exit_code"         orm:"exit_code"         description:""`
	Retryable       bool        `json:"retryable"         orm:"retryable"         description:""`
	Result          *gjson.Json `json:"result"            orm:"result"            description:""`
	ErrorMessage    string      `json:"error_message"     orm:"error_message"     description:""`
	CreatedBy       int64       `json:"created_by"        orm:"created_by"        description:""`
	UpdatedBy       int64       `json:"updated_by"        orm:"updated_by"        description:""`
	DeletedBy       int64       `json:"deleted_by"        orm:"deleted_by"        description:""`
	CreatedAt       *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
	DeletedAt       *gtime.Time `json:"deleted_at"        orm:"deleted_at"        description:""`
	LogBytes        int64       `json:"log_bytes"         orm:"log_bytes"         description:"已写入日志的累计计费字节（内容字节加每块固定开销），达到上限后不再写入"`
}
