// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysConfigChange is the golang structure of table sys_config_change for DAO operations like Where/Data.
type SysConfigChange struct {
	g.Meta    `orm:"table:sys_config_change, do:true"`
	Id        any         //
	TenantId  any         //
	ConfigKey any         //
	OldValue  any         // 修改前的自定义值；NULL 表示修改前使用默认值或平台值
	NewValue  any         // 修改后的自定义值；NULL 表示恢复默认
	CreatedBy any         //
	CreatedAt *gtime.Time //
}
