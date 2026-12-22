// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// FlowBotDao is the data access object for the table flow_bot.
type FlowBotDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  FlowBotColumns     // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// FlowBotColumns defines and stores column names for the table flow_bot.
type FlowBotColumns struct {
	Id        string //
	TenantId  string //
	Platform  string //
	Status    string //
	Settings  string // 加密的机器人应用配置；密钥不回显
	CreatedBy string //
	UpdatedBy string //
	CreatedAt string //
	UpdatedAt string //
}

// flowBotColumns holds the columns for the table flow_bot.
var flowBotColumns = FlowBotColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Platform:  "platform",
	Status:    "status",
	Settings:  "settings",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
}

// NewFlowBotDao creates and returns a new DAO object for table data access.
func NewFlowBotDao(handlers ...gdb.ModelHandler) *FlowBotDao {
	return &FlowBotDao{
		group:    "default",
		table:    "flow_bot",
		columns:  flowBotColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *FlowBotDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *FlowBotDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *FlowBotDao) Columns() FlowBotColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *FlowBotDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *FlowBotDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *FlowBotDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
