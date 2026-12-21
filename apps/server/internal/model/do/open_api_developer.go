// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiDeveloper is the golang structure of table open_api_developer for DAO operations like Where/Data.
type OpenApiDeveloper struct {
	g.Meta              `orm:"table:open_api_developer, do:true"`
	Id                  any         //
	TenantId            any         //
	MemberId            any         // 租户会员，可撤销引用：会员停用或删除后开发者的应用全部拒绝调用，资料保留
	DisplayName         any         //
	ContactName         any         //
	Website             any         //
	AgreementVersion    any         // 同意的开发者协议版本
	AgreementAcceptedAt *gtime.Time //
	Status              any         // 1 启用、2 停用；停用后开发者的应用全部拒绝调用
	Remark              any         //
	CreatedBy           any         // 操作人弱引用；开发者自己填写时为 0
	UpdatedBy           any         // 最后操作的管理员弱引用；开发者自己修改时为 0
	CreatedAt           *gtime.Time //
	UpdatedAt           *gtime.Time //
}
