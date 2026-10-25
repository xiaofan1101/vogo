// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDictType is the golang structure of table sys_dict_type for DAO operations like Where/Data.
type SysDictType struct {
	g.Meta    `orm:"table:sys_dict_type, do:true"`
	Id        any         //
	TenantId  any         //
	Name      any         // 字典名称
	Type      any         // 字典类型编码
	Status    any         //
	Sort      any         //
	Remark    any         //
	IsBuiltin any         // 系统内置字典：页面按固定值使用，不能删除、改编码或停用，字典项只能改显示
	CreatedBy any         //
	UpdatedBy any         //
	DeletedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
