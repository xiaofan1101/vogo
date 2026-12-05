// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysLog is the golang structure of table sys_log for DAO operations like Where/Data.
type SysLog struct {
	g.Meta       `orm:"table:sys_log, do:true"`
	Id           any         //
	TenantId     any         //
	Title        any         // 操作标题的翻译编码，读出时按查看人的语言渲染
	TextParams   *gjson.Json // 标题的参数（模块、操作），与标题编码一起渲染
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
