// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminPost is the golang structure of table admin_post for DAO operations like Where/Data.
type AdminPost struct {
	g.Meta    `orm:"table:admin_post, do:true"`
	Id        any         //
	TenantId  any         //
	Name      any         // 岗位名称
	Code      any         // 岗位编码
	Status    any         //
	Sort      any         //
	Remark    any         //
	CreatedBy any         //
	UpdatedBy any         //
	DeletedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
