// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OpenApiGroupDao is the data access object for the table open_api_group.
type OpenApiGroupDao struct {
	table    string              // table is the underlying table name of the DAO.
	group    string              // group is the database configuration group name of the current DAO.
	columns  OpenApiGroupColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler  // handlers for customized model modification.
}

// OpenApiGroupColumns defines and stores column names for the table open_api_group.
type OpenApiGroupColumns struct {
	Id        string //
	TenantId  string //
	Code      string //
	Name      string //
	NameEn    string //
	Status    string //
	Sort      string //
	Remark    string //
	CreatedBy string // 操作人弱引用；允许系统值 0 或人员删除后失联
	UpdatedBy string // 最后操作人弱引用；允许系统值 0 或人员删除后失联
	CreatedAt string //
	UpdatedAt string //
}

// openApiGroupColumns holds the columns for the table open_api_group.
var openApiGroupColumns = OpenApiGroupColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Code:      "code",
	Name:      "name",
	NameEn:    "name_en",
	Status:    "status",
	Sort:      "sort",
	Remark:    "remark",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
}

// NewOpenApiGroupDao creates and returns a new DAO object for table data access.
func NewOpenApiGroupDao(handlers ...gdb.ModelHandler) *OpenApiGroupDao {
	return &OpenApiGroupDao{
		group:    "default",
		table:    "open_api_group",
		columns:  openApiGroupColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OpenApiGroupDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OpenApiGroupDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OpenApiGroupDao) Columns() OpenApiGroupColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OpenApiGroupDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OpenApiGroupDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OpenApiGroupDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
