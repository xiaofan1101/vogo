// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SmsVariable is the golang structure of table sms_variable for DAO operations like Where/Data.
type SmsVariable struct {
	g.Meta    `orm:"table:sms_variable, do:true"`
	Id        any         //
	TenantId  any         //
	Code      any         //
	Name      any         //
	Example   any         //
	Status    any         //
	Remark    any         //
	CreatedBy any         //
	UpdatedBy any         //
	DeletedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
