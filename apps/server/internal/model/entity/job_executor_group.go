// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// JobExecutorGroup is the golang structure for table job_executor_group.
type JobExecutorGroup struct {
	Id               int64       `json:"id"                orm:"id"                description:""`
	TenantId         string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	Code             string      `json:"code"              orm:"code"              description:""`
	Name             string      `json:"name"              orm:"name"              description:""`
	Description      string      `json:"description"       orm:"description"       description:""`
	RouteStrategy    string      `json:"route_strategy"    orm:"route_strategy"    description:""`
	BlockStrategy    string      `json:"block_strategy"    orm:"block_strategy"    description:""`
	MaxConcurrency   int         `json:"max_concurrency"   orm:"max_concurrency"   description:""`
	Status           string      `json:"status"            orm:"status"            description:""`
	CreatedBy        int64       `json:"created_by"        orm:"created_by"        description:""`
	UpdatedBy        int64       `json:"updated_by"        orm:"updated_by"        description:""`
	DeletedBy        int64       `json:"deleted_by"        orm:"deleted_by"        description:""`
	CreatedAt        *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedAt        *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
	DeletedAt        *gtime.Time `json:"deleted_at"        orm:"deleted_at"        description:""`
	TrustedExecution bool        `json:"trusted_execution" orm:"trusted_execution" description:""`
}
