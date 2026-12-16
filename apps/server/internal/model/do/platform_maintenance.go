// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// PlatformMaintenance is the golang structure of table platform_maintenance for DAO operations like Where/Data.
type PlatformMaintenance struct {
	g.Meta        `orm:"table:platform_maintenance, do:true"`
	Id            any         // 固定为 true，保证只有一行
	StartedAt     *gtime.Time // 进入维护的时间
	StartedBy     any         // 设为维护的平台用户
	StartedByName any         // 设为维护的平台用户的账号名
}
