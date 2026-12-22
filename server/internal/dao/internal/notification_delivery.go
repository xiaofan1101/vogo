// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// NotificationDeliveryDao is the data access object for the table notification_delivery.
type NotificationDeliveryDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  NotificationDeliveryColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// NotificationDeliveryColumns defines and stores column names for the table notification_delivery.
type NotificationDeliveryColumns struct {
	Id             string //
	TenantId       string //
	NoticeId       string // 消息历史快照引用，可失联；发送前校验消息有效，删除消息取消排队
	UserId         string // 历史收件用户；发到群或 Webhook 时为0，每条通知每个目的地只发送一次
	Title          string //
	UserName       string //
	Channel        string //
	ReceiverMasked string // 收件地址脱敏快照，真实地址仅存于加密载荷
	TargetKey      string // 机器人渠道的目的地标识（群机器人地址、群或私信的人），不含地址和密钥；发送时配置里已没有这个目的地就取消。其他渠道为空
	Payload        string // 加密的接收地址、内容和短信模板变量快照；模板为可失联引用，发送时重新校验
	Status         string // queued排队，sending发送中，sent已交供应商，failed明确失败，unknown结果待确认，cancelled取消
	Attempts       string //
	ScheduledAt    string // 最早发送时间；机器人被限速时往后推，不计入发送次数
	LeaseUntil     string //
	SentAt         string //
	Error          string //
	TextParams     string // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	CreatedBy      string // 操作人弱引用，允许系统0或人员清理后失联
	CreatedAt      string //
	UpdatedAt      string //
}

// notificationDeliveryColumns holds the columns for the table notification_delivery.
var notificationDeliveryColumns = NotificationDeliveryColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	NoticeId:       "notice_id",
	UserId:         "user_id",
	Title:          "title",
	UserName:       "user_name",
	Channel:        "channel",
	ReceiverMasked: "receiver_masked",
	TargetKey:      "target_key",
	Payload:        "payload",
	Status:         "status",
	Attempts:       "attempts",
	ScheduledAt:    "scheduled_at",
	LeaseUntil:     "lease_until",
	SentAt:         "sent_at",
	Error:          "error",
	TextParams:     "text_params",
	CreatedBy:      "created_by",
	CreatedAt:      "created_at",
	UpdatedAt:      "updated_at",
}

// NewNotificationDeliveryDao creates and returns a new DAO object for table data access.
func NewNotificationDeliveryDao(handlers ...gdb.ModelHandler) *NotificationDeliveryDao {
	return &NotificationDeliveryDao{
		group:    "default",
		table:    "notification_delivery",
		columns:  notificationDeliveryColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *NotificationDeliveryDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *NotificationDeliveryDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *NotificationDeliveryDao) Columns() NotificationDeliveryColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *NotificationDeliveryDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *NotificationDeliveryDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *NotificationDeliveryDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
