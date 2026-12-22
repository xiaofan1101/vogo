// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobExecutionAttempt is the golang structure of table job_execution_attempt for DAO operations like Where/Data.
type JobExecutionAttempt struct {
	g.Meta          `orm:"table:job_execution_attempt, do:true"`
	Id              any         //
	TenantId        any         //
	ExecutionId     any         //
	ShardId         any         //
	AttemptNo       any         //
	AgentId         any         //
	RetryOf         any         //
	Status          any         //
	AvailableAt     *gtime.Time //
	LeaseToken      any         // 数据库单调递增 fencing token；Agent 协议以 opaque string 传输
	LeaseExpiresAt  *gtime.Time //
	DispatchedAt    *gtime.Time //
	AcknowledgedAt  *gtime.Time //
	StartedAt       *gtime.Time //
	LastHeartbeatAt *gtime.Time //
	FinishedAt      *gtime.Time //
	ExitCode        any         //
	Retryable       any         //
	Result          *gjson.Json //
	ErrorMessage    any         //
	AgentVersion    any         // 分配这次尝试时 Agent 的版本
	ScriptDigest    any         // 分配这次尝试时 Agent 报的 Python 脚本内容摘要（SHA-256），Go 脚本和 HTTP 任务为空
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
	LogBytes        any         // 已写入日志的累计计费字节（内容字节加每块固定开销），达到上限后不再写入
}
