// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminIdentityMappingDao is the data access object for the table admin_identity_mapping.
type AdminIdentityMappingDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  AdminIdentityMappingColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// AdminIdentityMappingColumns defines and stores column names for the table admin_identity_mapping.
type AdminIdentityMappingColumns struct {
	Id            string //
	TenantId      string // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId      string // 同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除
	ExternalGroup string // 直接组 DN、dept:组织ID 或 * 默认映射
	RoleId        string // 同租户有效非内置角色；映射保存时校验授权边界，目标失效时授权失效
	CreatedAt     string // 创建时间
}

// adminIdentityMappingColumns holds the columns for the table admin_identity_mapping.
var adminIdentityMappingColumns = AdminIdentityMappingColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	SourceId:      "source_id",
	ExternalGroup: "external_group",
	RoleId:        "role_id",
	CreatedAt:     "created_at",
}

// NewAdminIdentityMappingDao creates and returns a new DAO object for table data access.
func NewAdminIdentityMappingDao(handlers ...gdb.ModelHandler) *AdminIdentityMappingDao {
	return &AdminIdentityMappingDao{
		group:    "default",
		table:    "admin_identity_mapping",
		columns:  adminIdentityMappingColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminIdentityMappingDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminIdentityMappingDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminIdentityMappingDao) Columns() AdminIdentityMappingColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminIdentityMappingDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminIdentityMappingDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminIdentityMappingDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
