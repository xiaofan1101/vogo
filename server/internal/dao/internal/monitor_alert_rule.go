// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// MonitorAlertRuleDao is the data access object for the table monitor_alert_rule.
type MonitorAlertRuleDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  MonitorAlertRuleColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// MonitorAlertRuleColumns defines and stores column names for the table monitor_alert_rule.
type MonitorAlertRuleColumns struct {
	Id              string //
	TenantId        string //
	Name            string //
	Metric          string //
	Comparator      string //
	Threshold       string //
	WindowMinutes   string //
	ConsecutiveHits string //
	CooldownSeconds string //
	Channels        string //
	Receivers       string //
	BotIds          string // 选了机器人渠道时的告警机器人（alert_bot）编号，都发
	BotUserIds      string // 选了机器人渠道时另外私信的后台账号编号，发送时账号已停用的不发
	SilencedUntil   string //
	CurrentHits     string //
	LastEvaluatedAt string //
	LastNotifiedAt  string //
	Status          string //
	Remark          string //
	CreatedBy       string //
	UpdatedBy       string //
	DeletedBy       string //
	CreatedAt       string //
	UpdatedAt       string //
	DeletedAt       string //
	ObservedSince   string // 观察起点：连续检查从这个时间开始，离线时长和排队时长不早于它算起，避免停机、维护结束后误报
}

// monitorAlertRuleColumns holds the columns for the table monitor_alert_rule.
var monitorAlertRuleColumns = MonitorAlertRuleColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	Name:            "name",
	Metric:          "metric",
	Comparator:      "comparator",
	Threshold:       "threshold",
	WindowMinutes:   "window_minutes",
	ConsecutiveHits: "consecutive_hits",
	CooldownSeconds: "cooldown_seconds",
	Channels:        "channels",
	Receivers:       "receivers",
	BotIds:          "bot_ids",
	BotUserIds:      "bot_user_ids",
	SilencedUntil:   "silenced_until",
	CurrentHits:     "current_hits",
	LastEvaluatedAt: "last_evaluated_at",
	LastNotifiedAt:  "last_notified_at",
	Status:          "status",
	Remark:          "remark",
	CreatedBy:       "created_by",
	UpdatedBy:       "updated_by",
	DeletedBy:       "deleted_by",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
	DeletedAt:       "deleted_at",
	ObservedSince:   "observed_since",
}

// NewMonitorAlertRuleDao creates and returns a new DAO object for table data access.
func NewMonitorAlertRuleDao(handlers ...gdb.ModelHandler) *MonitorAlertRuleDao {
	return &MonitorAlertRuleDao{
		group:    "default",
		table:    "monitor_alert_rule",
		columns:  monitorAlertRuleColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *MonitorAlertRuleDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *MonitorAlertRuleDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *MonitorAlertRuleDao) Columns() MonitorAlertRuleColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *MonitorAlertRuleDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *MonitorAlertRuleDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *MonitorAlertRuleDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
