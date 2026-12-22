// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberGroupMenu is the golang structure of table tenant_member_group_menu for DAO operations like Where/Data.
type TenantMemberGroupMenu struct {
	g.Meta        `orm:"table:tenant_member_group_menu, do:true"`
	Id            any         //
	TenantId      any         //
	GroupId       any         //
	MenuId        any         //
	CreatedAt     *gtime.Time //
	DeletedBy     any         // 执行删除的后台用户 ID
	DeletedAt     *gtime.Time // 软删除时间；NULL 表示有效菜单授权
	DeleteBatchId any         // 所属会员菜单删除批次；NULL 表示独立取消授权
}
