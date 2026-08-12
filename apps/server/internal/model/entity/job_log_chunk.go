// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// JobLogChunk is the golang structure for table job_log_chunk.
type JobLogChunk struct {
	Id          int64       `json:"id"           orm:"id"           description:""`
	TenantId    string      `json:"tenant_id"    orm:"tenant_id"    description:""`
	ExecutionId int64       `json:"execution_id" orm:"execution_id" description:""`
	ShardId     int64       `json:"shard_id"     orm:"shard_id"     description:""`
	AttemptId   int64       `json:"attempt_id"   orm:"attempt_id"   description:""`
	Seq         int64       `json:"seq"          orm:"seq"          description:""`
	Stream      string      `json:"stream"       orm:"stream"       description:""`
	Level       string      `json:"level"        orm:"level"        description:""`
	Content     string      `json:"content"      orm:"content"      description:""`
	LoggedAt    *gtime.Time `json:"logged_at"    orm:"logged_at"    description:""`
	CreatedBy   int64       `json:"created_by"   orm:"created_by"   description:""`
	UpdatedBy   int64       `json:"updated_by"   orm:"updated_by"   description:""`
	DeletedBy   int64       `json:"deleted_by"   orm:"deleted_by"   description:""`
	CreatedAt   *gtime.Time `json:"created_at"   orm:"created_at"   description:""`
	UpdatedAt   *gtime.Time `json:"updated_at"   orm:"updated_at"   description:""`
	DeletedAt   *gtime.Time `json:"deleted_at"   orm:"deleted_at"   description:""`
}
