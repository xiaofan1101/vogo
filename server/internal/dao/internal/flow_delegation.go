// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// FlowDelegationDao is the data access object for the table flow_delegation.
type FlowDelegationDao struct {
	table    string                // table is the underlying table name of the DAO.
	group    string                // group is the database configuration group name of the current DAO.
	columns  FlowDelegationColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler    // handlers for customized model modification.
}

// FlowDelegationColumns defines and stores column names for the table flow_delegation.
type FlowDelegationColumns struct {
	Id         string //
	TenantId   string //
	UserId     string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	DelegateId string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	StartsAt   string //
	EndsAt     string //
	Enabled    string //
	Revision   string //
	UpdatedAt  string //
}

// flowDelegationColumns holds the columns for the table flow_delegation.
var flowDelegationColumns = FlowDelegationColumns{
	Id:         "id",
	TenantId:   "tenant_id",
	UserId:     "user_id",
	DelegateId: "delegate_id",
	StartsAt:   "starts_at",
	EndsAt:     "ends_at",
	Enabled:    "enabled",
	Revision:   "revision",
	UpdatedAt:  "updated_at",
}

// NewFlowDelegationDao creates and returns a new DAO object for table data access.
func NewFlowDelegationDao(handlers ...gdb.ModelHandler) *FlowDelegationDao {
	return &FlowDelegationDao{
		group:    "default",
		table:    "flow_delegation",
		columns:  flowDelegationColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *FlowDelegationDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *FlowDelegationDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *FlowDelegationDao) Columns() FlowDelegationColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *FlowDelegationDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *FlowDelegationDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *FlowDelegationDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
