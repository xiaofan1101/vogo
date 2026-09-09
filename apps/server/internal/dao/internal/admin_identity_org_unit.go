// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminIdentityOrgUnitDao is the data access object for the table admin_identity_org_unit.
type AdminIdentityOrgUnitDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  AdminIdentityOrgUnitColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// AdminIdentityOrgUnitColumns defines and stores column names for the table admin_identity_org_unit.
type AdminIdentityOrgUnitColumns struct {
	Id               string //
	TenantId         string // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId         string // 同租户 admin_identity_source.id；身份源仅停用不硬删除
	ExternalId       string // 来源内稳定对象 ID，改名移动不改变绑定
	ParentExternalId string // 来源组织父 ID；空值为导入根
	DeptId           string // 同租户生成部门的强关系，源部门失联只标记缺失，业务部门保留历史
	Status           string // 业务状态，不等同本地后台账号启停状态
	UpdatedAt        string // 更新时间
	ExternalName     string // 来源部门名称，用于查看来源树
}

// adminIdentityOrgUnitColumns holds the columns for the table admin_identity_org_unit.
var adminIdentityOrgUnitColumns = AdminIdentityOrgUnitColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	SourceId:         "source_id",
	ExternalId:       "external_id",
	ParentExternalId: "parent_external_id",
	DeptId:           "dept_id",
	Status:           "status",
	UpdatedAt:        "updated_at",
	ExternalName:     "external_name",
}

// NewAdminIdentityOrgUnitDao creates and returns a new DAO object for table data access.
func NewAdminIdentityOrgUnitDao(handlers ...gdb.ModelHandler) *AdminIdentityOrgUnitDao {
	return &AdminIdentityOrgUnitDao{
		group:    "default",
		table:    "admin_identity_org_unit",
		columns:  adminIdentityOrgUnitColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminIdentityOrgUnitDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminIdentityOrgUnitDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminIdentityOrgUnitDao) Columns() AdminIdentityOrgUnitColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminIdentityOrgUnitDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminIdentityOrgUnitDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminIdentityOrgUnitDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
