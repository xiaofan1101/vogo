// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantInvoice is the golang structure of table tenant_invoice for DAO operations like Where/Data.
type TenantInvoice struct {
	g.Meta       `orm:"table:tenant_invoice, do:true"`
	Id           any         //
	TenantId     any         //
	OrderId      any         //
	Title        any         //
	TaxNo        any         //
	AmountCents  any         //
	Status       any         // 状态: applied已申请 issued已开具 rejected已驳回 voided已作废
	Remark       any         //
	CreatedBy    any         //
	UpdatedBy    any         //
	DeletedBy    any         //
	CreatedAt    *gtime.Time //
	UpdatedAt    *gtime.Time //
	DeletedAt    *gtime.Time //
	InvoiceNo    any         // 发票号码
	IssuedAt     *gtime.Time // 开具时间
	AttachmentId any         // 电子发票附件ID
	FileUrl      any         // 电子发票文件地址
}
