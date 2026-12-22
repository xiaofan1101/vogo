// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// NotificationChannelDao is the data access object for the table notification_channel.
type NotificationChannelDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  NotificationChannelColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// NotificationChannelColumns defines and stores column names for the table notification_channel.
type NotificationChannelColumns struct {
	Id        string //
	TenantId  string //
	Channel   string //
	Status    string //
	Settings  string // 加密的SMTP、短信、机器人或Webhook配置；密钥和完整网关URL不回显
	CreatedBy string // 操作人弱引用，允许系统0或人员清理后失联
	UpdatedBy string // 最后操作人弱引用，允许人员清理后失联
	CreatedAt string //
	UpdatedAt string //
}

// notificationChannelColumns holds the columns for the table notification_channel.
var notificationChannelColumns = NotificationChannelColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Channel:   "channel",
	Status:    "status",
	Settings:  "settings",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
}

// NewNotificationChannelDao creates and returns a new DAO object for table data access.
func NewNotificationChannelDao(handlers ...gdb.ModelHandler) *NotificationChannelDao {
	return &NotificationChannelDao{
		group:    "default",
		table:    "notification_channel",
		columns:  notificationChannelColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *NotificationChannelDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *NotificationChannelDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *NotificationChannelDao) Columns() NotificationChannelColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *NotificationChannelDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *NotificationChannelDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *NotificationChannelDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
