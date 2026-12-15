// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMaintenance is the golang structure for table tenant_maintenance.
type TenantMaintenance struct {
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	Reason        string      `json:"reason"          orm:"reason"          description:"原因: restore 恢复回原租户/member_restore 从备份恢复会员资料"`
	TaskId        string      `json:"task_id"         orm:"task_id"         description:"对应的任务编号（tenant_restore.id 或 tenant_member_restore.id）"`
	StartedAt     *gtime.Time `json:"started_at"      orm:"started_at"      description:"进入维护的时间"`
	StartedBy     int64       `json:"started_by"      orm:"started_by"      description:"发起恢复的平台用户"`
	StartedByName string      `json:"started_by_name" orm:"started_by_name" description:"发起恢复的平台用户的账号名"`
}
