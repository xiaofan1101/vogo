// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobAlertEventDao is the data access object for the table job_alert_event.
type JobAlertEventDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  JobAlertEventColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// JobAlertEventColumns defines and stores column names for the table job_alert_event.
type JobAlertEventColumns struct {
	Id           string //
	TenantId     string //
	RuleId       string //
	JobId        string //
	ExecutionId  string //
	EventType    string //
	Channel      string //
	Receiver     string //
	DedupeKey    string //
	Status       string //
	Payload      string //
	RetryCount   string //
	ScheduledAt  string //
	SentAt       string //
	ErrorMessage string //
	TextParams   string // error_message 的参数：系统写的原因和失败原因存翻译编码，读出时按查看人的语言渲染
	CreatedBy    string //
	UpdatedBy    string //
	DeletedBy    string //
	CreatedAt    string //
	UpdatedAt    string //
	DeletedAt    string //
}

// jobAlertEventColumns holds the columns for the table job_alert_event.
var jobAlertEventColumns = JobAlertEventColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	RuleId:       "rule_id",
	JobId:        "job_id",
	ExecutionId:  "execution_id",
	EventType:    "event_type",
	Channel:      "channel",
	Receiver:     "receiver",
	DedupeKey:    "dedupe_key",
	Status:       "status",
	Payload:      "payload",
	RetryCount:   "retry_count",
	ScheduledAt:  "scheduled_at",
	SentAt:       "sent_at",
	ErrorMessage: "error_message",
	TextParams:   "text_params",
	CreatedBy:    "created_by",
	UpdatedBy:    "updated_by",
	DeletedBy:    "deleted_by",
	CreatedAt:    "created_at",
	UpdatedAt:    "updated_at",
	DeletedAt:    "deleted_at",
}

// NewJobAlertEventDao creates and returns a new DAO object for table data access.
func NewJobAlertEventDao(handlers ...gdb.ModelHandler) *JobAlertEventDao {
	return &JobAlertEventDao{
		group:    "default",
		table:    "job_alert_event",
		columns:  jobAlertEventColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobAlertEventDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobAlertEventDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobAlertEventDao) Columns() JobAlertEventColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobAlertEventDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobAlertEventDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *JobAlertEventDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
