// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysRuleActionDefinitionDao is the data access object for the table sys_rule_action_definition.
type SysRuleActionDefinitionDao struct {
	table    string                         // table is the underlying table name of the DAO.
	group    string                         // group is the database configuration group name of the current DAO.
	columns  SysRuleActionDefinitionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler             // handlers for customized model modification.
}

// SysRuleActionDefinitionColumns defines and stores column names for the table sys_rule_action_definition.
type SysRuleActionDefinitionColumns struct {
	Id           string //
	TenantId     string //
	Scope        string //
	ActionType   string //
	ExecutorType string //
	ActionGroup  string //
	Title        string //
	Description  string //
	AsyncOnly    string //
	ParamSchema  string //
	ConfigSchema string //
	Status       string //
	Remark       string //
	CreatedBy    string //
	UpdatedBy    string //
	DeletedBy    string //
	CreatedAt    string //
	UpdatedAt    string //
	DeletedAt    string //
}

// sysRuleActionDefinitionColumns holds the columns for the table sys_rule_action_definition.
var sysRuleActionDefinitionColumns = SysRuleActionDefinitionColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	Scope:        "scope",
	ActionType:   "action_type",
	ExecutorType: "executor_type",
	ActionGroup:  "action_group",
	Title:        "title",
	Description:  "description",
	AsyncOnly:    "async_only",
	ParamSchema:  "param_schema",
	ConfigSchema: "config_schema",
	Status:       "status",
	Remark:       "remark",
	CreatedBy:    "created_by",
	UpdatedBy:    "updated_by",
	DeletedBy:    "deleted_by",
	CreatedAt:    "created_at",
	UpdatedAt:    "updated_at",
	DeletedAt:    "deleted_at",
}

// NewSysRuleActionDefinitionDao creates and returns a new DAO object for table data access.
func NewSysRuleActionDefinitionDao(handlers ...gdb.ModelHandler) *SysRuleActionDefinitionDao {
	return &SysRuleActionDefinitionDao{
		group:    "default",
		table:    "sys_rule_action_definition",
		columns:  sysRuleActionDefinitionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysRuleActionDefinitionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysRuleActionDefinitionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysRuleActionDefinitionDao) Columns() SysRuleActionDefinitionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysRuleActionDefinitionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysRuleActionDefinitionDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysRuleActionDefinitionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
