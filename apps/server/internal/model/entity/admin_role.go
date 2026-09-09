// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminRole is the golang structure for table admin_role.
type AdminRole struct {
	Id               int64       `json:"id"                orm:"id"                description:""`                                           //
	TenantId         string      `json:"tenant_id"         orm:"tenant_id"         description:""`                                           //
	Name             string      `json:"name"              orm:"name"              description:"角色名称"`                                       // 角色名称
	Code             string      `json:"code"              orm:"code"              description:"角色编码"`                                       // 角色编码
	DataScope        int         `json:"data_scope"        orm:"data_scope"        description:"数据范围(1全部 2本部门 3部门及下级 4仅本人)"`                 // 数据范围(1全部 2本部门 3部门及下级 4仅本人)
	FieldPermissions *gjson.Json `json:"field_permissions" orm:"field_permissions" description:"字段权限码数组"`                                    // 字段权限码数组
	ApiPermissions   *gjson.Json `json:"api_permissions"   orm:"api_permissions"   description:"显式开放 API 许可；不含后台菜单权限，不支持通配"`                 // 显式开放 API 许可；不含后台菜单权限，不支持通配
	ValidFrom        *gtime.Time `json:"valid_from"        orm:"valid_from"        description:"角色生效时间"`                                     // 角色生效时间
	ValidUntil       *gtime.Time `json:"valid_until"       orm:"valid_until"       description:"角色失效时间"`                                     // 角色失效时间
	Status           int         `json:"status"            orm:"status"            description:""`                                           //
	Sort             int         `json:"sort"              orm:"sort"              description:""`                                           //
	Remark           string      `json:"remark"            orm:"remark"            description:""`                                           //
	CreatedBy        int64       `json:"created_by"        orm:"created_by"        description:""`                                           //
	UpdatedBy        int64       `json:"updated_by"        orm:"updated_by"        description:""`                                           //
	DeletedBy        int64       `json:"deleted_by"        orm:"deleted_by"        description:""`                                           //
	CreatedAt        *gtime.Time `json:"created_at"        orm:"created_at"        description:""`                                           //
	UpdatedAt        *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`                                           //
	DeletedAt        *gtime.Time `json:"deleted_at"        orm:"deleted_at"        description:""`                                           //
	IsBuiltin        bool        `json:"is_builtin"        orm:"is_builtin"        description:"是否系统内置角色"`                                   // 是否系统内置角色
	DeleteBatchId    int64       `json:"delete_batch_id"   orm:"delete_batch_id"   description:"当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑"` // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}
