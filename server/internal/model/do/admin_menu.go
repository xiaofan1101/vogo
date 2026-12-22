// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminMenu is the golang structure of table admin_menu for DAO operations like Where/Data.
type AdminMenu struct {
	g.Meta        `orm:"table:admin_menu, do:true"`
	Id            any         //
	TenantId      any         //
	Pid           any         // 父级ID
	Level         any         // 层级深度
	TreePath      any         // 关系路径
	Name          any         // 菜单名称(路由名)
	Title         any         // 菜单标题(显示名)
	Path          any         // 路由路径
	Component     any         // 组件路径
	Icon          any         // 图标
	Type          any         // 类型(1目录 2菜单 3按钮)
	AuthCode      any         // 权限码
	Redirect      any         // 重定向地址
	HideInMenu    any         // 是否隐藏菜单
	AffixTab      any         // 是否固定标签页
	KeepAlive     any         // 是否缓存页面
	Link          any         // 外链地址(新窗口打开)
	IframeSrc     any         // 内嵌页面地址
	Status        any         //
	Sort          any         //
	Remark        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
	DeleteBatchId any         // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}
