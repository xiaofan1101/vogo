// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysRuleDao is the data access object for the table sys_rule.
type SysRuleDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SysRuleColumns     // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SysRuleColumns defines and stores column names for the table sys_rule.
type SysRuleColumns struct {
	Id                  string //
	TenantId            string //
	SetId               string //
	Scope               string //
	Name                string //
	Code                string //
	EventType           string //
	DecisionType        string //
	Decision            string //
	ConditionExpression string //
	ConditionJson       string //
	Priority            string //
	StopOnMatch         string //
	Status              string //
	Remark              string //
	CreatedBy           string //
	UpdatedBy           string //
	DeletedBy           string //
	CreatedAt           string //
	UpdatedAt           string //
	DeletedAt           string //
}

// sysRuleColumns holds the columns for the table sys_rule.
var sysRuleColumns = SysRuleColumns{
	Id:                  "id",
	TenantId:            "tenant_id",
	SetId:               "set_id",
	Scope:               "scope",
	Name:                "name",
	Code:                "code",
	EventType:           "event_type",
	DecisionType:        "decision_type",
	Decision:            "decision",
	ConditionExpression: "condition_expression",
	ConditionJson:       "condition_json",
	Priority:            "priority",
	StopOnMatch:         "stop_on_match",
	Status:              "status",
	Remark:              "remark",
	CreatedBy:           "created_by",
	UpdatedBy:           "updated_by",
	DeletedBy:           "deleted_by",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
	DeletedAt:           "deleted_at",
}

// NewSysRuleDao creates and returns a new DAO object for table data access.
func NewSysRuleDao(handlers ...gdb.ModelHandler) *SysRuleDao {
	return &SysRuleDao{
		group:    "default",
		table:    "sys_rule",
		columns:  sysRuleColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysRuleDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysRuleDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysRuleDao) Columns() SysRuleColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysRuleDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysRuleDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysRuleDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
