// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysApp is the golang structure of table sys_app for DAO operations like Where/Data.
type SysApp struct {
	g.Meta    `orm:"table:sys_app, do:true"`
	Id        any         //
	TenantId  any         //
	Name      any         //
	Code      any         //
	Type      any         //
	Status    any         //
	Sort      any         //
	Remark    any         //
	CreatedBy any         //
	UpdatedBy any         //
	DeletedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
