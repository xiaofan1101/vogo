// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDictData is the golang structure of table sys_dict_data for DAO operations like Where/Data.
type SysDictData struct {
	g.Meta         `orm:"table:sys_dict_data, do:true"`
	Id             any         //
	TenantId       any         //
	DictType       any         //
	Label          any         //
	Value          any         //
	CssClass       any         //
	ListClass      any         //
	IsDefault      any         //
	Status         any         //
	Sort           any         //
	Remark         any         //
	CreatedBy      any         //
	UpdatedBy      any         //
	DeletedBy      any         //
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
	DeletedAt      *gtime.Time //
	DeleteParentId any         // 软删除时的原父记录 ID，防止同名父记录重建后关联错位
}
