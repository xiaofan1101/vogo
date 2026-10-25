// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDictType is the golang structure for table sys_dict_type.
type SysDictType struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Name      string      `json:"name"       orm:"name"       description:"字典名称"`
	Type      string      `json:"type"       orm:"type"       description:"字典类型编码"`
	Status    int         `json:"status"     orm:"status"     description:""`
	Sort      int         `json:"sort"       orm:"sort"       description:""`
	Remark    string      `json:"remark"     orm:"remark"     description:""`
	IsBuiltin bool        `json:"is_builtin" orm:"is_builtin" description:"系统内置字典：页面按固定值使用，不能删除、改编码或停用，字典项只能改显示"`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:""`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:""`
	DeletedBy int64       `json:"deleted_by" orm:"deleted_by" description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
	DeletedAt *gtime.Time `json:"deleted_at" orm:"deleted_at" description:""`
}
