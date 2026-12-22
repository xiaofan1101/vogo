// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantInvoiceDao is the data access object for the table tenant_invoice.
type TenantInvoiceDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  TenantInvoiceColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// TenantInvoiceColumns defines and stores column names for the table tenant_invoice.
type TenantInvoiceColumns struct {
	Id           string //
	TenantId     string //
	OrderId      string //
	Title        string //
	TaxNo        string //
	AmountCents  string //
	Status       string // 状态: applied已申请 issued已开具 rejected已驳回 voided已作废
	Remark       string //
	CreatedBy    string //
	UpdatedBy    string //
	DeletedBy    string //
	CreatedAt    string //
	UpdatedAt    string //
	DeletedAt    string //
	InvoiceNo    string // 发票号码
	IssuedAt     string // 开具时间
	AttachmentId string // 电子发票附件ID
	FileUrl      string // 电子发票文件地址
}

// tenantInvoiceColumns holds the columns for the table tenant_invoice.
var tenantInvoiceColumns = TenantInvoiceColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	OrderId:      "order_id",
	Title:        "title",
	TaxNo:        "tax_no",
	AmountCents:  "amount_cents",
	Status:       "status",
	Remark:       "remark",
	CreatedBy:    "created_by",
	UpdatedBy:    "updated_by",
	DeletedBy:    "deleted_by",
	CreatedAt:    "created_at",
	UpdatedAt:    "updated_at",
	DeletedAt:    "deleted_at",
	InvoiceNo:    "invoice_no",
	IssuedAt:     "issued_at",
	AttachmentId: "attachment_id",
	FileUrl:      "file_url",
}

// NewTenantInvoiceDao creates and returns a new DAO object for table data access.
func NewTenantInvoiceDao(handlers ...gdb.ModelHandler) *TenantInvoiceDao {
	return &TenantInvoiceDao{
		group:    "default",
		table:    "tenant_invoice",
		columns:  tenantInvoiceColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantInvoiceDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantInvoiceDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantInvoiceDao) Columns() TenantInvoiceColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantInvoiceDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantInvoiceDao) Ctx(ctx context.Context) *gdb.Model {
	model := dao.DB().Model(dao.table)
	for _, handler := range dao.handlers {
		model = handler(model)
	}
	return model.Safe().Ctx(ctx)
}

// Transaction wraps the transaction logic using function f.
// It rolls back the transaction and returns the error if function f returns a non-nil error.
// It commits the transaction and returns nil if function f returns nil.
//
// Note: Do not commit or roll back the transaction in function f,
// as it is automatically handled by this function.
func (dao *TenantInvoiceDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
