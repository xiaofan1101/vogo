// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OpenApiDeveloperDao is the data access object for the table open_api_developer.
type OpenApiDeveloperDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  OpenApiDeveloperColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// OpenApiDeveloperColumns defines and stores column names for the table open_api_developer.
type OpenApiDeveloperColumns struct {
	Id                  string //
	TenantId            string //
	MemberId            string // 租户会员，可撤销引用：会员停用或删除后开发者的应用全部拒绝调用，资料保留
	DisplayName         string //
	ContactName         string //
	Website             string //
	AgreementVersion    string // 同意的开发者协议版本
	AgreementAcceptedAt string //
	Status              string // 1 启用、2 停用；停用后开发者的应用全部拒绝调用
	Remark              string //
	CreatedBy           string // 操作人弱引用；开发者自己填写时为 0
	UpdatedBy           string // 最后操作的管理员弱引用；开发者自己修改时为 0
	CreatedAt           string //
	UpdatedAt           string //
}

// openApiDeveloperColumns holds the columns for the table open_api_developer.
var openApiDeveloperColumns = OpenApiDeveloperColumns{
	Id:                  "id",
	TenantId:            "tenant_id",
	MemberId:            "member_id",
	DisplayName:         "display_name",
	ContactName:         "contact_name",
	Website:             "website",
	AgreementVersion:    "agreement_version",
	AgreementAcceptedAt: "agreement_accepted_at",
	Status:              "status",
	Remark:              "remark",
	CreatedBy:           "created_by",
	UpdatedBy:           "updated_by",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
}

// NewOpenApiDeveloperDao creates and returns a new DAO object for table data access.
func NewOpenApiDeveloperDao(handlers ...gdb.ModelHandler) *OpenApiDeveloperDao {
	return &OpenApiDeveloperDao{
		group:    "default",
		table:    "open_api_developer",
		columns:  openApiDeveloperColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OpenApiDeveloperDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OpenApiDeveloperDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OpenApiDeveloperDao) Columns() OpenApiDeveloperColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OpenApiDeveloperDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OpenApiDeveloperDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OpenApiDeveloperDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
