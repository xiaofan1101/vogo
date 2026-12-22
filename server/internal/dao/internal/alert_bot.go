// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AlertBotDao is the data access object for the table alert_bot.
type AlertBotDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  AlertBotColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// AlertBotColumns defines and stores column names for the table alert_bot.
type AlertBotColumns struct {
	Id        string //
	TenantId  string //
	Name      string //
	Platform  string //
	Status    string //
	Settings  string // 加密的机器人配置（群机器人地址、机器人应用两种，各自启停）；密钥和完整地址不回显
	Remark    string //
	CreatedBy string //
	UpdatedBy string //
	CreatedAt string //
	UpdatedAt string //
}

// alertBotColumns holds the columns for the table alert_bot.
var alertBotColumns = AlertBotColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Name:      "name",
	Platform:  "platform",
	Status:    "status",
	Settings:  "settings",
	Remark:    "remark",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
}

// NewAlertBotDao creates and returns a new DAO object for table data access.
func NewAlertBotDao(handlers ...gdb.ModelHandler) *AlertBotDao {
	return &AlertBotDao{
		group:    "default",
		table:    "alert_bot",
		columns:  alertBotColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AlertBotDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AlertBotDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AlertBotDao) Columns() AlertBotColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AlertBotDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AlertBotDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AlertBotDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
