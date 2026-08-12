// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigApp is the golang structure of table config_app for DAO operations like Where/Data.
type ConfigApp struct {
	g.Meta      `orm:"table:config_app, do:true"`
	Id          any         //
	TenantId    any         //
	AppId       any         //
	Name        any         //
	Owner       any         //
	Description any         //
	Status      any         //
	CreatedBy   any         //
	UpdatedBy   any         //
	DeletedBy   any         //
	CreatedAt   *gtime.Time //
	UpdatedAt   *gtime.Time //
	DeletedAt   *gtime.Time //
}
