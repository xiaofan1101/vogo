// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SmsSendLogDao is the data access object for the table sms_send_log.
type SmsSendLogDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SmsSendLogColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SmsSendLogColumns defines and stores column names for the table sms_send_log.
type SmsSendLogColumns struct {
	Id                string //
	TenantId          string //
	RequestId         string //
	TemplateId        string //
	TemplateCode      string //
	PhoneMasked       string //
	PhoneHash         string //
	TemplateSnapshot  string //
	Variables         string //
	Provider          string //
	ProviderMessageId string //
	Status            string //
	Error             string //
	TextParams        string // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	SentAt            string //
	FinishedAt        string // 发送有结果（成功、失败或结果未知）的时间；为空表示还在排队或发送中。日志外发按它推进进度
	CreatedBy         string //
	CreatedAt         string //
}

// smsSendLogColumns holds the columns for the table sms_send_log.
var smsSendLogColumns = SmsSendLogColumns{
	Id:                "id",
	TenantId:          "tenant_id",
	RequestId:         "request_id",
	TemplateId:        "template_id",
	TemplateCode:      "template_code",
	PhoneMasked:       "phone_masked",
	PhoneHash:         "phone_hash",
	TemplateSnapshot:  "template_snapshot",
	Variables:         "variables",
	Provider:          "provider",
	ProviderMessageId: "provider_message_id",
	Status:            "status",
	Error:             "error",
	TextParams:        "text_params",
	SentAt:            "sent_at",
	FinishedAt:        "finished_at",
	CreatedBy:         "created_by",
	CreatedAt:         "created_at",
}

// NewSmsSendLogDao creates and returns a new DAO object for table data access.
func NewSmsSendLogDao(handlers ...gdb.ModelHandler) *SmsSendLogDao {
	return &SmsSendLogDao{
		group:    "default",
		table:    "sms_send_log",
		columns:  smsSendLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SmsSendLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SmsSendLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SmsSendLogDao) Columns() SmsSendLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SmsSendLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SmsSendLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SmsSendLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
