// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysLog is the golang structure of table sys_log for DAO operations like Where/Data.
type SysLog struct {
	g.Meta       `orm:"table:sys_log, do:true"`
	Id           any         //
	TenantId     any         //
	Title        any         //
	Method       any         //
	Url          any         //
	Ip           any         //
	UserAgent    any         //
	RequestBody  any         //
	ResponseBody any         //
	Status       any         //
	Duration     any         //
	UserId       any         //
	Username     any         //
	CreatedAt    *gtime.Time //
}
