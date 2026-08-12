// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobLogChunk is the golang structure of table job_log_chunk for DAO operations like Where/Data.
type JobLogChunk struct {
	g.Meta      `orm:"table:job_log_chunk, do:true"`
	Id          any         //
	TenantId    any         //
	ExecutionId any         //
	ShardId     any         //
	AttemptId   any         //
	Seq         any         //
	Stream      any         //
	Level       any         //
	Content     any         //
	LoggedAt    *gtime.Time //
	CreatedBy   any         //
	UpdatedBy   any         //
	DeletedBy   any         //
	CreatedAt   *gtime.Time //
	UpdatedAt   *gtime.Time //
	DeletedAt   *gtime.Time //
}
