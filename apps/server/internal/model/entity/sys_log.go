// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysLog is the golang structure for table sys_log.
type SysLog struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	Title        string      `json:"title"         orm:"title"         description:"操作标题的翻译编码，读出时按查看人的语言渲染"`
	TextParams   *gjson.Json `json:"text_params"   orm:"text_params"   description:"标题的参数（模块、操作），与标题编码一起渲染"`
	Method       string      `json:"method"        orm:"method"        description:""`
	Url          string      `json:"url"           orm:"url"           description:""`
	Ip           string      `json:"ip"            orm:"ip"            description:""`
	UserAgent    string      `json:"user_agent"    orm:"user_agent"    description:""`
	RequestBody  string      `json:"request_body"  orm:"request_body"  description:""`
	ResponseBody string      `json:"response_body" orm:"response_body" description:""`
	ChangeDetail *gjson.Json `json:"change_detail" orm:"change_detail" description:"变更前后：业务交给本次请求的变更列表（对象类型、编号、动作、改前、改后），请求成功时由操作日志中间件写入；空数组表示没有"`
	TargetType   string      `json:"target_type"   orm:"target_type"   description:"操作对象类型：第一条变更的对象类型（如 tenant、role），没有变更时为空"`
	TargetIds    *gjson.Json `json:"target_ids"    orm:"target_ids"    description:"操作对象编号列表：本次请求变更的全部对象编号，按操作对象查询用；空数组表示没有"`
	TraceId      string      `json:"trace_id"      orm:"trace_id"      description:"请求的链路编号，与服务器日志对照用"`
	FinishedAt   *gtime.Time `json:"finished_at"   orm:"finished_at"   description:"请求结束、结果写好的时间；为空表示结果待确认。日志外发按它推进进度"`
	Status       int         `json:"status"        orm:"status"        description:""`
	Duration     int         `json:"duration"      orm:"duration"      description:""`
	UserId       int64       `json:"user_id"       orm:"user_id"       description:""`
	Username     string      `json:"username"      orm:"username"      description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
}
