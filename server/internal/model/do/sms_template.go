// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SmsTemplate is the golang structure of table sms_template for DAO operations like Where/Data.
type SmsTemplate struct {
	g.Meta             `orm:"table:sms_template, do:true"`
	Id                 any         //
	TenantId           any         //
	Code               any         //
	Name               any         //
	Content            any         //
	ProviderTemplateId any         //
	Signature          any         //
	Status             any         //
	Remark             any         //
	CreatedBy          any         //
	UpdatedBy          any         //
	DeletedBy          any         //
	CreatedAt          *gtime.Time //
	UpdatedAt          *gtime.Time //
	DeletedAt          *gtime.Time //
}
