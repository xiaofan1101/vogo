// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentRuntimeEnvironment is the golang structure for table agent_runtime_environment.
type AgentRuntimeEnvironment struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	Code          string      `json:"code"            orm:"code"            description:""`
	Name          string      `json:"name"            orm:"name"            description:""`
	Description   string      `json:"description"     orm:"description"     description:""`
	IsDefault     bool        `json:"is_default"      orm:"is_default"      description:""`
	Status        string      `json:"status"          orm:"status"          description:""`
	CreatedBy     int64       `json:"created_by"      orm:"created_by"      description:""`
	UpdatedBy     int64       `json:"updated_by"      orm:"updated_by"      description:""`
	DeletedBy     int64       `json:"deleted_by"      orm:"deleted_by"      description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	DeletedAt     *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:""`
	DeleteBatchId int64       `json:"delete_batch_id" orm:"delete_batch_id" description:"所属主记录删除批次；独立删除为空"`
}
