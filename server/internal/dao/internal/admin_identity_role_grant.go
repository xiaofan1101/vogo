// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminIdentityRoleGrantDao is the data access object for the table admin_identity_role_grant.
type AdminIdentityRoleGrantDao struct {
	table    string                        // table is the underlying table name of the DAO.
	group    string                        // group is the database configuration group name of the current DAO.
	columns  AdminIdentityRoleGrantColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler            // handlers for customized model modification.
}

// AdminIdentityRoleGrantColumns defines and stores column names for the table admin_identity_role_grant.
type AdminIdentityRoleGrantColumns struct {
	Id         string //
	TenantId   string // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId   string // 同租户 admin_identity_source.id；身份源仅停用不硬删除
	IdentityId string // 同租户、同来源 admin_external_identity.id
	MappingId  string // 同租户、同来源 admin_identity_mapping.id
	UserId     string // 同租户后台用户强关系；撤销身份或删除账号时清理该派生授权
	RoleId     string // 同租户非内置角色，始终复验有效性
	CreatedAt  string // 创建时间
}

// adminIdentityRoleGrantColumns holds the columns for the table admin_identity_role_grant.
var adminIdentityRoleGrantColumns = AdminIdentityRoleGrantColumns{
	Id:         "id",
	TenantId:   "tenant_id",
	SourceId:   "source_id",
	IdentityId: "identity_id",
	MappingId:  "mapping_id",
	UserId:     "user_id",
	RoleId:     "role_id",
	CreatedAt:  "created_at",
}

// NewAdminIdentityRoleGrantDao creates and returns a new DAO object for table data access.
func NewAdminIdentityRoleGrantDao(handlers ...gdb.ModelHandler) *AdminIdentityRoleGrantDao {
	return &AdminIdentityRoleGrantDao{
		group:    "default",
		table:    "admin_identity_role_grant",
		columns:  adminIdentityRoleGrantColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminIdentityRoleGrantDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminIdentityRoleGrantDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminIdentityRoleGrantDao) Columns() AdminIdentityRoleGrantColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminIdentityRoleGrantDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminIdentityRoleGrantDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminIdentityRoleGrantDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
