// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiCallLog is the golang structure of table open_api_call_log for DAO operations like Where/Data.
type OpenApiCallLog struct {
	g.Meta         `orm:"table:open_api_call_log, do:true"`
	Id             any         //
	TenantId       any         //
	AppId          any         // 调用方应用，允许失联的弱引用；公开接口为 0
	TokenKey       any         // Token 的 Key ID，不含密钥
	RegistrationId any         // 接口注册记录，允许失联的弱引用
	ApiCode        any         //
	Method         any         //
	Path           any         // 实际请求路径，不含查询串
	ClientIp       any         //
	UserAgent      any         //
	HttpStatus     any         //
	Result         any         // ok 通过、denied 被拒、limited 限流或配额、error 业务出错
	Reason         any         // 被拒原因编码，通过时为空
	DurationMs     any         //
	TraceId        any         //
	CreatedAt      *gtime.Time //
}
