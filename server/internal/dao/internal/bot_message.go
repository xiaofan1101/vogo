// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// BotMessageDao is the data access object for the table bot_message.
type BotMessageDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  BotMessageColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// BotMessageColumns defines and stores column names for the table bot_message.
type BotMessageColumns struct {
	Id           string //
	TenantId     string //
	SourceKind   string // 来源模块，如 flow
	SourceKey    string // 来源模块里这次事件的标识；同一事件对同一目的地只入队一次
	ConfigOwner  string // 机器人配置归哪个模块，发送时按它和 config_id 读配置
	ConfigId     string //
	Platform     string //
	TargetKind   string //
	TargetKey    string // 目的地标识，不含地址和密钥；发送时配置里已没有这个目的地就取消，不会改发到别处
	ReceiverName string // 入队时的群名或收信人姓名，只用于显示
	Title        string //
	Payload      string // 加密的消息内容和收信人编号，不含机器人密钥
	Status       string // queued排队，sending发送中，sent平台已接收，failed失败，cancelled取消
	Attempts     string //
	ScheduledAt  string // 最早发送时间；被限速时往后推，不计入发送次数
	LeaseUntil   string //
	SentAt       string //
	Error        string //
	TextParams   string // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	CreatedBy    string //
	CreatedAt    string //
	UpdatedAt    string //
}

// botMessageColumns holds the columns for the table bot_message.
var botMessageColumns = BotMessageColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	SourceKind:   "source_kind",
	SourceKey:    "source_key",
	ConfigOwner:  "config_owner",
	ConfigId:     "config_id",
	Platform:     "platform",
	TargetKind:   "target_kind",
	TargetKey:    "target_key",
	ReceiverName: "receiver_name",
	Title:        "title",
	Payload:      "payload",
	Status:       "status",
	Attempts:     "attempts",
	ScheduledAt:  "scheduled_at",
	LeaseUntil:   "lease_until",
	SentAt:       "sent_at",
	Error:        "error",
	TextParams:   "text_params",
	CreatedBy:    "created_by",
	CreatedAt:    "created_at",
	UpdatedAt:    "updated_at",
}

// NewBotMessageDao creates and returns a new DAO object for table data access.
func NewBotMessageDao(handlers ...gdb.ModelHandler) *BotMessageDao {
	return &BotMessageDao{
		group:    "default",
		table:    "bot_message",
		columns:  botMessageColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *BotMessageDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *BotMessageDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *BotMessageDao) Columns() BotMessageColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *BotMessageDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *BotMessageDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *BotMessageDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
