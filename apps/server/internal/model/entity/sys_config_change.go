// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysConfigChange is the golang structure for table sys_config_change.
type SysConfigChange struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	ConfigKey string      `json:"config_key" orm:"config_key" description:""`
	OldValue  string      `json:"old_value"  orm:"old_value"  description:"修改前的自定义值；NULL 表示修改前使用默认值或平台值"`
	NewValue  string      `json:"new_value"  orm:"new_value"  description:"修改后的自定义值；NULL 表示恢复默认"`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
}
