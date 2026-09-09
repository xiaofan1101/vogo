// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminRole is the golang structure of table admin_role for DAO operations like Where/Data.
type AdminRole struct {
	g.Meta           `orm:"table:admin_role, do:true"`
	Id               any         //
	TenantId         any         //
	Name             any         // 角色名称
	Code             any         // 角色编码
	DataScope        any         // 数据范围(1全部 2本部门 3部门及下级 4仅本人)
	FieldPermissions *gjson.Json // 字段权限码数组
	ApiPermissions   *gjson.Json // 显式开放 API 许可；不含后台菜单权限，不支持通配
	ValidFrom        *gtime.Time // 角色生效时间
	ValidUntil       *gtime.Time // 角色失效时间
	Status           any         //
	Sort             any         //
	Remark           any         //
	CreatedBy        any         //
	UpdatedBy        any         //
	DeletedBy        any         //
	CreatedAt        *gtime.Time //
	UpdatedAt        *gtime.Time //
	DeletedAt        *gtime.Time //
	IsBuiltin        any         // 是否系统内置角色
	DeleteBatchId    any         // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}
