// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminRoleDao is the data access object for the table admin_role.
type AdminRoleDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  AdminRoleColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// AdminRoleColumns defines and stores column names for the table admin_role.
type AdminRoleColumns struct {
	Id               string //
	TenantId         string //
	Name             string // 角色名称
	Code             string // 角色编码
	DataScope        string // 数据范围(1全部 2本部门 3部门及下级 4仅本人)
	FieldPermissions string // 字段权限码数组
	ApiPermissions   string // 显式开放 API 许可；不含后台菜单权限，不支持通配
	ValidFrom        string // 角色生效时间
	ValidUntil       string // 角色失效时间
	Status           string //
	Sort             string //
	Remark           string //
	CreatedBy        string //
	UpdatedBy        string //
	DeletedBy        string //
	CreatedAt        string //
	UpdatedAt        string //
	DeletedAt        string //
	IsBuiltin        string // 是否系统内置角色
	DeleteBatchId    string // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}

// adminRoleColumns holds the columns for the table admin_role.
var adminRoleColumns = AdminRoleColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	Name:             "name",
	Code:             "code",
	DataScope:        "data_scope",
	FieldPermissions: "field_permissions",
	ApiPermissions:   "api_permissions",
	ValidFrom:        "valid_from",
	ValidUntil:       "valid_until",
	Status:           "status",
	Sort:             "sort",
	Remark:           "remark",
	CreatedBy:        "created_by",
	UpdatedBy:        "updated_by",
	DeletedBy:        "deleted_by",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
	DeletedAt:        "deleted_at",
	IsBuiltin:        "is_builtin",
	DeleteBatchId:    "delete_batch_id",
}

// NewAdminRoleDao creates and returns a new DAO object for table data access.
func NewAdminRoleDao(handlers ...gdb.ModelHandler) *AdminRoleDao {
	return &AdminRoleDao{
		group:    "default",
		table:    "admin_role",
		columns:  adminRoleColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminRoleDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminRoleDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminRoleDao) Columns() AdminRoleColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminRoleDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminRoleDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminRoleDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
