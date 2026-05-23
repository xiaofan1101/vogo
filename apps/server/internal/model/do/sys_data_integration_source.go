// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDataIntegrationSource is the golang structure of table sys_data_integration_source for DAO operations like Where/Data.
type SysDataIntegrationSource struct {
	g.Meta     `orm:"table:sys_data_integration_source, do:true"`
	Id         any         //
	TenantId   any         //
	Name       any         //
	Code       any         //
	SourceType any         //
	Config     *gjson.Json //
	Status     any         //
	Remark     any         //
	CreatedBy  any         //
	UpdatedBy  any         //
	DeletedBy  any         //
	CreatedAt  *gtime.Time //
	UpdatedAt  *gtime.Time //
	DeletedAt  *gtime.Time //
}
