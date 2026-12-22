// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowTask is the golang structure for table flow_task.
type FlowTask struct {
	Id             int64       `json:"id"               orm:"id"               description:""`
	TenantId       string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	InstanceId     int64       `json:"instance_id"      orm:"instance_id"      description:"同租户强关系，写入时验证，随父记录清理"`
	StepIndex      int         `json:"step_index"       orm:"step_index"       description:""`
	StepName       string      `json:"step_name"        orm:"step_name"        description:""`
	Round          int         `json:"round"            orm:"round"            description:""`
	AssigneeId     int64       `json:"assignee_id"      orm:"assignee_id"      description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	AssigneeName   string      `json:"assignee_name"    orm:"assignee_name"    description:""`
	OriginalUserId int64       `json:"original_user_id" orm:"original_user_id" description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	Kind           string      `json:"kind"             orm:"kind"             description:""`
	Status         string      `json:"status"           orm:"status"           description:""`
	DueAt          *gtime.Time `json:"due_at"           orm:"due_at"           description:""`
	RemindedAt     *gtime.Time `json:"reminded_at"      orm:"reminded_at"      description:""`
	CreatedAt      *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	CompletedAt    *gtime.Time `json:"completed_at"     orm:"completed_at"     description:""`
}
