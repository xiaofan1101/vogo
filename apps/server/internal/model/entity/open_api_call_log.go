// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiCallLog is the golang structure for table open_api_call_log.
type OpenApiCallLog struct {
	Id             int64       `json:"id"              orm:"id"              description:""`
	TenantId       string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	AppId          int64       `json:"app_id"          orm:"app_id"          description:"调用方应用，允许失联的弱引用；公开接口为 0"`
	TokenKey       string      `json:"token_key"       orm:"token_key"       description:"Token 的 Key ID，不含密钥"`
	RegistrationId int64       `json:"registration_id" orm:"registration_id" description:"接口注册记录，允许失联的弱引用"`
	ApiCode        string      `json:"api_code"        orm:"api_code"        description:""`
	Method         string      `json:"method"          orm:"method"          description:""`
	Path           string      `json:"path"            orm:"path"            description:"实际请求路径，不含查询串"`
	ClientIp       string      `json:"client_ip"       orm:"client_ip"       description:""`
	UserAgent      string      `json:"user_agent"      orm:"user_agent"      description:""`
	HttpStatus     int         `json:"http_status"     orm:"http_status"     description:""`
	Result         string      `json:"result"          orm:"result"          description:"ok 通过、denied 被拒、limited 限流或配额、error 业务出错"`
	Reason         string      `json:"reason"          orm:"reason"          description:"被拒原因编码，通过时为空"`
	DurationMs     int         `json:"duration_ms"     orm:"duration_ms"     description:""`
	TraceId        string      `json:"trace_id"        orm:"trace_id"        description:""`
	CreatedAt      *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
}
