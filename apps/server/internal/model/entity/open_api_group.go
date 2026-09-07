// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiGroup is the golang structure for table open_api_group.
type OpenApiGroup struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Code      string      `json:"code"       orm:"code"       description:""`
	Name      string      `json:"name"       orm:"name"       description:""`
	NameEn    string      `json:"name_en"    orm:"name_en"    description:""`
	Status    int         `json:"status"     orm:"status"     description:""`
	Sort      int         `json:"sort"       orm:"sort"       description:""`
	Remark    string      `json:"remark"     orm:"remark"     description:""`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:"操作人弱引用；允许系统值 0 或人员删除后失联"`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:"最后操作人弱引用；允许系统值 0 或人员删除后失联"`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
}
