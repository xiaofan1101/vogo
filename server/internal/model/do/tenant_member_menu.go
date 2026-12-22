// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberMenu is the golang structure of table tenant_member_menu for DAO operations like Where/Data.
type TenantMemberMenu struct {
	g.Meta        `orm:"table:tenant_member_menu, do:true"`
	Id            any         //
	TenantId      any         //
	Pid           any         //
	Name          any         //
	Path          any         //
	Icon          any         //
	MenuType      any         //
	External      any         //
	Status        any         //
	Sort          any         //
	Remark        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
	DeleteBatchId any         // 当前会员菜单软删除批次，用于恢复同批次分组授权
}
