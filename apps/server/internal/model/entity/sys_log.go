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
	ChangeDetail string      `json:"change_detail" orm:"change_detail" description:"变更前后：业务在修改的同一事务里写入的改前、改后状态（JSON），目前用于角色权限；空表示没有"`
	Status       int         `json:"status"        orm:"status"        description:""`
	Duration     int         `json:"duration"      orm:"duration"      description:""`
	UserId       int64       `json:"user_id"       orm:"user_id"       description:""`
	Username     string      `json:"username"      orm:"username"      description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
}
