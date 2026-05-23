// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDataIntegrationSink is the golang structure for table sys_data_integration_sink.
type SysDataIntegrationSink struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Name      string      `json:"name"       orm:"name"       description:""`
	Code      string      `json:"code"       orm:"code"       description:""`
	SinkType  string      `json:"sink_type"  orm:"sink_type"  description:""`
	Config    *gjson.Json `json:"config"     orm:"config"     description:""`
	Status    int         `json:"status"     orm:"status"     description:""`
	Remark    string      `json:"remark"     orm:"remark"     description:""`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:""`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:""`
	DeletedBy int64       `json:"deleted_by" orm:"deleted_by" description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
	DeletedAt *gtime.Time `json:"deleted_at" orm:"deleted_at" description:""`
}
