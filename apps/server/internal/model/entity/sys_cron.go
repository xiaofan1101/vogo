// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysCron is the golang structure for table sys_cron.
type SysCron struct {
	Id             int64       `json:"id"              orm:"id"              description:""`
	TenantId       string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	Name           string      `json:"name"            orm:"name"            description:""`
	GroupName      string      `json:"group_name"      orm:"group_name"      description:""`
	InvokeTarget   string      `json:"invoke_target"   orm:"invoke_target"   description:""`
	CronExpression string      `json:"cron_expression" orm:"cron_expression" description:""`
	MisfirePolicy  int         `json:"misfire_policy"  orm:"misfire_policy"  description:""`
	Concurrent     bool        `json:"concurrent"      orm:"concurrent"      description:""`
	Status         int         `json:"status"          orm:"status"          description:""`
	Sort           int         `json:"sort"            orm:"sort"            description:""`
	Remark         string      `json:"remark"          orm:"remark"          description:""`
	CreatedBy      int64       `json:"created_by"      orm:"created_by"      description:""`
	UpdatedBy      int64       `json:"updated_by"      orm:"updated_by"      description:""`
	DeletedBy      int64       `json:"deleted_by"      orm:"deleted_by"      description:""`
	CreatedAt      *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt      *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	DeletedAt      *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:""`
}
