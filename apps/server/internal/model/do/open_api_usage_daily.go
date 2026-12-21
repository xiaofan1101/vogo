// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiUsageDaily is the golang structure of table open_api_usage_daily for DAO operations like Where/Data.
type OpenApiUsageDaily struct {
	g.Meta        `orm:"table:open_api_usage_daily, do:true"`
	Id            any         //
	TenantId      any         //
	StatDate      *gtime.Time // UTC 自然日
	AppId         any         // 调用方应用，允许失联的弱引用；公开接口为 0
	ApiCode       any         //
	Total         any         //
	Ok            any         //
	Denied        any         //
	Limited       any         //
	Error         any         //
	DurationMsSum any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
}
