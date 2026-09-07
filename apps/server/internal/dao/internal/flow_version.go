// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// FlowVersionDao is the data access object for the table flow_version.
type FlowVersionDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  FlowVersionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// FlowVersionColumns defines and stores column names for the table flow_version.
type FlowVersionColumns struct {
	Id           string //
	TenantId     string //
	DefinitionId string // 同租户强关系，写入时验证，随父记录清理
	Version      string //
	Name         string //
	Category     string //
	Config       string //
	CreatedBy    string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	CreatedAt    string //
}

// flowVersionColumns holds the columns for the table flow_version.
var flowVersionColumns = FlowVersionColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	DefinitionId: "definition_id",
	Version:      "version",
	Name:         "name",
	Category:     "category",
	Config:       "config",
	CreatedBy:    "created_by",
	CreatedAt:    "created_at",
}

// NewFlowVersionDao creates and returns a new DAO object for table data access.
func NewFlowVersionDao(handlers ...gdb.ModelHandler) *FlowVersionDao {
	return &FlowVersionDao{
		group:    "default",
		table:    "flow_version",
		columns:  flowVersionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *FlowVersionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *FlowVersionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *FlowVersionDao) Columns() FlowVersionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *FlowVersionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *FlowVersionDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *FlowVersionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
