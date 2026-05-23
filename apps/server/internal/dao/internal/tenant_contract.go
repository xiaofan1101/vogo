// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantContractDao is the data access object for the table tenant_contract.
type TenantContractDao struct {
	table    string                // table is the underlying table name of the DAO.
	group    string                // group is the database configuration group name of the current DAO.
	columns  TenantContractColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler    // handlers for customized model modification.
}

// TenantContractColumns defines and stores column names for the table tenant_contract.
type TenantContractColumns struct {
	Id            string //
	TenantId      string //
	OrderId       string //
	Name          string //
	AttachmentId  string //
	AttachmentUrl string //
	Status        string // 状态: draft草稿 reviewing审核中 approved已通过 rejected已驳回 signed已签署 archived已归档
	Remark        string //
	CreatedBy     string //
	UpdatedBy     string //
	DeletedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
	DeletedAt     string //
	ReviewedBy    string //
	ReviewedAt    string // 审核时间
	ArchivedAt    string // 归档时间
}

// tenantContractColumns holds the columns for the table tenant_contract.
var tenantContractColumns = TenantContractColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	OrderId:       "order_id",
	Name:          "name",
	AttachmentId:  "attachment_id",
	AttachmentUrl: "attachment_url",
	Status:        "status",
	Remark:        "remark",
	CreatedBy:     "created_by",
	UpdatedBy:     "updated_by",
	DeletedBy:     "deleted_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
	DeletedAt:     "deleted_at",
	ReviewedBy:    "reviewed_by",
	ReviewedAt:    "reviewed_at",
	ArchivedAt:    "archived_at",
}

// NewTenantContractDao creates and returns a new DAO object for table data access.
func NewTenantContractDao(handlers ...gdb.ModelHandler) *TenantContractDao {
	return &TenantContractDao{
		group:    "default",
		table:    "tenant_contract",
		columns:  tenantContractColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantContractDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantContractDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantContractDao) Columns() TenantContractColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantContractDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantContractDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantContractDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
