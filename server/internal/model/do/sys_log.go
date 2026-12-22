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
	ChangeDetail *gjson.Json // 变更前后：业务交给本次请求的变更列表（对象类型、编号、动作、改前、改后），请求成功时由操作日志中间件写入；空数组表示没有
	TargetType   any         // 操作对象类型：第一条变更的对象类型（如 tenant、role），没有变更时为空
	TargetIds    *gjson.Json // 操作对象编号列表：本次请求变更的全部对象编号，按操作对象查询用；空数组表示没有
	TraceId      any         // 请求的链路编号，与服务器日志对照用
	FinishedAt   *gtime.Time // 请求结束、结果写好的时间；为空表示结果待确认。日志外发按它推进进度
	Status       any         //
	Duration     any         //
	UserId       any         //
	Username     any         //
	CreatedAt    *gtime.Time //
}
