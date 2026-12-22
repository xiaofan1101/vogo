// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// NotificationMessageTemplateDao is the data access object for the table notification_message_template.
type NotificationMessageTemplateDao struct {
	table    string                             // table is the underlying table name of the DAO.
	group    string                             // group is the database configuration group name of the current DAO.
	columns  NotificationMessageTemplateColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                 // handlers for customized model modification.
}

// NotificationMessageTemplateColumns defines and stores column names for the table notification_message_template.
type NotificationMessageTemplateColumns struct {
	Id        string //
	TenantId  string //
	Code      string //
	Name      string //
	Title     string //
	Content   string //
	Channels  string // 发布时建议的渠道；应用模板不绕过发送权限和渠道启用校验
	Status    string //
	Remark    string //
	CreatedBy string // 创建人弱引用，可为系统0
	UpdatedBy string // 更新人弱引用，可失联
	CreatedAt string //
	UpdatedAt string //
}

// notificationMessageTemplateColumns holds the columns for the table notification_message_template.
var notificationMessageTemplateColumns = NotificationMessageTemplateColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Code:      "code",
	Name:      "name",
	Title:     "title",
	Content:   "content",
	Channels:  "channels",
	Status:    "status",
	Remark:    "remark",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
}

// NewNotificationMessageTemplateDao creates and returns a new DAO object for table data access.
func NewNotificationMessageTemplateDao(handlers ...gdb.ModelHandler) *NotificationMessageTemplateDao {
	return &NotificationMessageTemplateDao{
		group:    "default",
		table:    "notification_message_template",
		columns:  notificationMessageTemplateColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *NotificationMessageTemplateDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *NotificationMessageTemplateDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *NotificationMessageTemplateDao) Columns() NotificationMessageTemplateColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *NotificationMessageTemplateDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *NotificationMessageTemplateDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *NotificationMessageTemplateDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
