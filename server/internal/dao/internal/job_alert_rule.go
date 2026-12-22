// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobAlertRuleDao is the data access object for the table job_alert_rule.
type JobAlertRuleDao struct {
	table    string              // table is the underlying table name of the DAO.
	group    string              // group is the database configuration group name of the current DAO.
	columns  JobAlertRuleColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler  // handlers for customized model modification.
}

// JobAlertRuleColumns defines and stores column names for the table job_alert_rule.
type JobAlertRuleColumns struct {
	Id              string //
	TenantId        string //
	JobId           string // 关联任务 ID；0 表示全局规则，匹配本租户所有任务
	Name            string //
	EventTypes      string //
	Channel         string //
	Receivers       string //
	BotIds          string // 渠道为机器人时选的告警机器人（alert_bot）编号，都发
	BotUserIds      string // 渠道为机器人时另外私信的后台账号编号，发送时账号已停用的不发
	CooldownSeconds string //
	Status          string //
	CreatedBy       string //
	UpdatedBy       string //
	DeletedBy       string //
	CreatedAt       string //
	UpdatedAt       string //
	DeletedAt       string //
}

// jobAlertRuleColumns holds the columns for the table job_alert_rule.
var jobAlertRuleColumns = JobAlertRuleColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	JobId:           "job_id",
	Name:            "name",
	EventTypes:      "event_types",
	Channel:         "channel",
	Receivers:       "receivers",
	BotIds:          "bot_ids",
	BotUserIds:      "bot_user_ids",
	CooldownSeconds: "cooldown_seconds",
	Status:          "status",
	CreatedBy:       "created_by",
	UpdatedBy:       "updated_by",
	DeletedBy:       "deleted_by",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
	DeletedAt:       "deleted_at",
}

// NewJobAlertRuleDao creates and returns a new DAO object for table data access.
func NewJobAlertRuleDao(handlers ...gdb.ModelHandler) *JobAlertRuleDao {
	return &JobAlertRuleDao{
		group:    "default",
		table:    "job_alert_rule",
		columns:  jobAlertRuleColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobAlertRuleDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobAlertRuleDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobAlertRuleDao) Columns() JobAlertRuleColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobAlertRuleDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobAlertRuleDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *JobAlertRuleDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
