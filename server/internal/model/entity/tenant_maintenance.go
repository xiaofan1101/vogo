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
	StartedAt     *gtime.Time `json:"started_at"      orm:"started_at"      description:"进入维护的时间"`
	StartedBy     int64       `json:"started_by"      orm:"started_by"      description:"设为维护的平台用户"`
	StartedByName string      `json:"started_by_name" orm:"started_by_name" description:"设为维护的平台用户的账号名"`
}
