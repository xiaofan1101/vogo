// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDataIntegrationFieldTemplate is the golang structure of table sys_data_integration_field_template for DAO operations like Where/Data.
type SysDataIntegrationFieldTemplate struct {
	g.Meta    `orm:"table:sys_data_integration_field_template, do:true"`
	Id        any         //
	TenantId  any         //
	Scope     any         //
	EventType any         //
	Title     any         //
	Fields    *gjson.Json //
	Examples  *gjson.Json //
	Status    any         //
	Remark    any         //
	CreatedBy any         //
	UpdatedBy any         //
	DeletedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
