// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDataIntegrationFieldTemplate is the golang structure for table sys_data_integration_field_template.
type SysDataIntegrationFieldTemplate struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Scope     string      `json:"scope"      orm:"scope"      description:""`
	EventType string      `json:"event_type" orm:"event_type" description:""`
	Title     string      `json:"title"      orm:"title"      description:""`
	Fields    *gjson.Json `json:"fields"     orm:"fields"     description:""`
	Examples  *gjson.Json `json:"examples"   orm:"examples"   description:""`
	Status    int         `json:"status"     orm:"status"     description:""`
	Remark    string      `json:"remark"     orm:"remark"     description:""`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:""`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:""`
	DeletedBy int64       `json:"deleted_by" orm:"deleted_by" description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
	DeletedAt *gtime.Time `json:"deleted_at" orm:"deleted_at" description:""`
}
