// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysCronLog is the golang structure for table sys_cron_log.
type SysCronLog struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	TaskName     string      `json:"task_name"     orm:"task_name"     description:""`
	InvokeTarget string      `json:"invoke_target" orm:"invoke_target" description:""`
	Status       int         `json:"status"        orm:"status"        description:""`
	Error        string      `json:"error"         orm:"error"         description:""`
	Duration     int         `json:"duration"      orm:"duration"      description:""`
	StartedAt    *gtime.Time `json:"started_at"    orm:"started_at"    description:""`
	FinishedAt   *gtime.Time `json:"finished_at"   orm:"finished_at"   description:""`
	RetryOf      int64       `json:"retry_of"      orm:"retry_of"      description:""`
}
