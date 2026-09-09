// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminMenu is the golang structure for table admin_menu.
type AdminMenu struct {
	Id            int64       `json:"id"              orm:"id"              description:""`                                           //
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`                                           //
	Pid           int64       `json:"pid"             orm:"pid"             description:"父级ID"`                                       // 父级ID
	Level         int         `json:"level"           orm:"level"           description:"层级深度"`                                       // 层级深度
	TreePath      string      `json:"tree_path"       orm:"tree_path"       description:"关系路径"`                                       // 关系路径
	Name          string      `json:"name"            orm:"name"            description:"菜单名称(路由名)"`                                  // 菜单名称(路由名)
	Title         string      `json:"title"           orm:"title"           description:"菜单标题(显示名)"`                                  // 菜单标题(显示名)
	Path          string      `json:"path"            orm:"path"            description:"路由路径"`                                       // 路由路径
	Component     string      `json:"component"       orm:"component"       description:"组件路径"`                                       // 组件路径
	Icon          string      `json:"icon"            orm:"icon"            description:"图标"`                                         // 图标
	Type          int         `json:"type"            orm:"type"            description:"类型(1目录 2菜单 3按钮)"`                            // 类型(1目录 2菜单 3按钮)
	AuthCode      string      `json:"auth_code"       orm:"auth_code"       description:"权限码"`                                        // 权限码
	Redirect      string      `json:"redirect"        orm:"redirect"        description:"重定向地址"`                                      // 重定向地址
	HideInMenu    bool        `json:"hide_in_menu"    orm:"hide_in_menu"    description:"是否隐藏菜单"`                                     // 是否隐藏菜单
	AffixTab      bool        `json:"affix_tab"       orm:"affix_tab"       description:"是否固定标签页"`                                    // 是否固定标签页
	Status        int         `json:"status"          orm:"status"          description:""`                                           //
	Sort          int         `json:"sort"            orm:"sort"            description:""`                                           //
	Remark        string      `json:"remark"          orm:"remark"          description:""`                                           //
	CreatedBy     int64       `json:"created_by"      orm:"created_by"      description:""`                                           //
	UpdatedBy     int64       `json:"updated_by"      orm:"updated_by"      description:""`                                           //
	DeletedBy     int64       `json:"deleted_by"      orm:"deleted_by"      description:""`                                           //
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`                                           //
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`                                           //
	DeletedAt     *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:""`                                           //
	DeleteBatchId int64       `json:"delete_batch_id" orm:"delete_batch_id" description:"当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑"` // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}
