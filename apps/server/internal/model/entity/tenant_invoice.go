// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantInvoice is the golang structure for table tenant_invoice.
type TenantInvoice struct {
	Id           string      `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	OrderId      string      `json:"order_id"      orm:"order_id"      description:""`
	Title        string      `json:"title"         orm:"title"         description:""`
	TaxNo        string      `json:"tax_no"        orm:"tax_no"        description:""`
	AmountCents  int64       `json:"amount_cents"  orm:"amount_cents"  description:""`
	Status       string      `json:"status"        orm:"status"        description:"状态: applied已申请 issued已开具 rejected已驳回 voided已作废"`
	Remark       string      `json:"remark"        orm:"remark"        description:""`
	CreatedBy    int64       `json:"created_by"    orm:"created_by"    description:""`
	UpdatedBy    int64       `json:"updated_by"    orm:"updated_by"    description:""`
	DeletedBy    int64       `json:"deleted_by"    orm:"deleted_by"    description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
	UpdatedAt    *gtime.Time `json:"updated_at"    orm:"updated_at"    description:""`
	DeletedAt    *gtime.Time `json:"deleted_at"    orm:"deleted_at"    description:""`
	InvoiceNo    string      `json:"invoice_no"    orm:"invoice_no"    description:"发票号码"`
	IssuedAt     *gtime.Time `json:"issued_at"     orm:"issued_at"     description:"开具时间"`
	AttachmentId int64       `json:"attachment_id" orm:"attachment_id" description:"电子发票附件ID"`
	FileUrl      string      `json:"file_url"      orm:"file_url"      description:"电子发票文件地址"`
}
