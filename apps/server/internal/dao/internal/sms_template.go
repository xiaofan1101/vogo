// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SmsTemplateDao is the data access object for the table sms_template.
type SmsTemplateDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SmsTemplateColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SmsTemplateColumns defines and stores column names for the table sms_template.
type SmsTemplateColumns struct {
	Id                 string //
	TenantId           string //
	Code               string //
	Name               string //
	Content            string //
	ProviderTemplateId string //
	Signature          string //
	Status             string //
	Remark             string //
	CreatedBy          string //
	UpdatedBy          string //
	DeletedBy          string //
	CreatedAt          string //
	UpdatedAt          string //
	DeletedAt          string //
}

// smsTemplateColumns holds the columns for the table sms_template.
var smsTemplateColumns = SmsTemplateColumns{
	Id:                 "id",
	TenantId:           "tenant_id",
	Code:               "code",
	Name:               "name",
	Content:            "content",
	ProviderTemplateId: "provider_template_id",
	Signature:          "signature",
	Status:             "status",
	Remark:             "remark",
	CreatedBy:          "created_by",
	UpdatedBy:          "updated_by",
	DeletedBy:          "deleted_by",
	CreatedAt:          "created_at",
	UpdatedAt:          "updated_at",
	DeletedAt:          "deleted_at",
}

// NewSmsTemplateDao creates and returns a new DAO object for table data access.
func NewSmsTemplateDao(handlers ...gdb.ModelHandler) *SmsTemplateDao {
	return &SmsTemplateDao{
		group:    "default",
		table:    "sms_template",
		columns:  smsTemplateColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SmsTemplateDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SmsTemplateDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SmsTemplateDao) Columns() SmsTemplateColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SmsTemplateDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SmsTemplateDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SmsTemplateDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
