// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysAttachment is the golang structure of table sys_attachment for DAO operations like Where/Data.
type SysAttachment struct {
	g.Meta    `orm:"table:sys_attachment, do:true"`
	Id        any         //
	TenantId  any         //
	Name      any         //
	Url       any         //
	Size      any         //
	Ext       any         //
	MimeType  any         //
	Driver    any         //
	Path      any         //
	Status    any         //
	CreatedBy any         //
	CreatedAt *gtime.Time //
	UpdatedBy any         //
	DeletedBy any         //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
