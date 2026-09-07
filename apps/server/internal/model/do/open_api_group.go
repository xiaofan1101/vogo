// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiGroup is the golang structure of table open_api_group for DAO operations like Where/Data.
type OpenApiGroup struct {
	g.Meta    `orm:"table:open_api_group, do:true"`
	Id        any         //
	TenantId  any         //
	Code      any         //
	Name      any         //
	NameEn    any         //
	Status    any         //
	Sort      any         //
	Remark    any         //
	CreatedBy any         // 操作人弱引用；允许系统值 0 或人员删除后失联
	UpdatedBy any         // 最后操作人弱引用；允许系统值 0 或人员删除后失联
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
}
