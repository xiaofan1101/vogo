// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// LogForwardCursor is the golang structure for table log_forward_cursor.
type LogForwardCursor struct {
	TargetId  int64       `json:"target_id"  orm:"target_id"  description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	LogType   string      `json:"log_type"   orm:"log_type"   description:""`
	LastTime  *gtime.Time `json:"last_time"  orm:"last_time"  description:""`
	LastId    int64       `json:"last_id"    orm:"last_id"    description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
}
