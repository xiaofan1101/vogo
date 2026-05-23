// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysRuleSetDao is the data access object for the table sys_rule_set.
type SysRuleSetDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SysRuleSetColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SysRuleSetColumns defines and stores column names for the table sys_rule_set.
type SysRuleSetColumns struct {
	Id        string //
	TenantId  string //
	Scope     string //
	Name      string //
	Code      string //
	Scene     string //
	Status    string //
	Sort      string //
	Remark    string //
	CreatedBy string //
	UpdatedBy string //
	DeletedBy string //
	CreatedAt string //
	UpdatedAt string //
	DeletedAt string //
}

// sysRuleSetColumns holds the columns for the table sys_rule_set.
var sysRuleSetColumns = SysRuleSetColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Scope:     "scope",
	Name:      "name",
	Code:      "code",
	Scene:     "scene",
	Status:    "status",
	Sort:      "sort",
	Remark:    "remark",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	DeletedBy: "deleted_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
	DeletedAt: "deleted_at",
}

// NewSysRuleSetDao creates and returns a new DAO object for table data access.
func NewSysRuleSetDao(handlers ...gdb.ModelHandler) *SysRuleSetDao {
	return &SysRuleSetDao{
		group:    "default",
		table:    "sys_rule_set",
		columns:  sysRuleSetColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysRuleSetDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysRuleSetDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysRuleSetDao) Columns() SysRuleSetColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysRuleSetDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysRuleSetDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysRuleSetDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
