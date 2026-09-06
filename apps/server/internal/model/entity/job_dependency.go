// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// JobDependency is the golang structure for table job_dependency.
type JobDependency struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	ParentJobId   int64       `json:"parent_job_id"   orm:"parent_job_id"   description:""`
	ChildJobId    int64       `json:"child_job_id"    orm:"child_job_id"    description:""`
	Condition     string      `json:"condition"       orm:"condition"       description:""`
	Sort          int         `json:"sort"            orm:"sort"            description:""`
	Status        string      `json:"status"          orm:"status"          description:""`
	CreatedBy     int64       `json:"created_by"      orm:"created_by"      description:""`
	UpdatedBy     int64       `json:"updated_by"      orm:"updated_by"      description:""`
	DeletedBy     int64       `json:"deleted_by"      orm:"deleted_by"      description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	DeletedAt     *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:""`
	DeleteBatchId int64       `json:"delete_batch_id" orm:"delete_batch_id" description:"所属主记录删除批次；独立删除为空"`
}
