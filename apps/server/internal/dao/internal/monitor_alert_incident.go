// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// MonitorAlertIncidentDao is the data access object for the table monitor_alert_incident.
type MonitorAlertIncidentDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  MonitorAlertIncidentColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// MonitorAlertIncidentColumns defines and stores column names for the table monitor_alert_incident.
type MonitorAlertIncidentColumns struct {
	Id              string //
	TenantId        string //
	RuleId          string //
	DedupeKey       string //
	Metric          string //
	Status          string //
	CurrentValue    string //
	ThresholdValue  string //
	StartedAt       string //
	LastSeenAt      string //
	AcknowledgedBy  string //
	AcknowledgedAt  string //
	ResolvedBy      string //
	ResolvedAt      string //
	OccurrenceCount string //
	Summary         string //
	TextParams      string // summary 的参数：摘要存翻译编码，读出时按查看人的语言渲染
	Detail          string //
	CreatedAt       string //
	UpdatedAt       string //
	DeletedAt       string //
}

// monitorAlertIncidentColumns holds the columns for the table monitor_alert_incident.
var monitorAlertIncidentColumns = MonitorAlertIncidentColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	RuleId:          "rule_id",
	DedupeKey:       "dedupe_key",
	Metric:          "metric",
	Status:          "status",
	CurrentValue:    "current_value",
	ThresholdValue:  "threshold_value",
	StartedAt:       "started_at",
	LastSeenAt:      "last_seen_at",
	AcknowledgedBy:  "acknowledged_by",
	AcknowledgedAt:  "acknowledged_at",
	ResolvedBy:      "resolved_by",
	ResolvedAt:      "resolved_at",
	OccurrenceCount: "occurrence_count",
	Summary:         "summary",
	TextParams:      "text_params",
	Detail:          "detail",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
	DeletedAt:       "deleted_at",
}

// NewMonitorAlertIncidentDao creates and returns a new DAO object for table data access.
func NewMonitorAlertIncidentDao(handlers ...gdb.ModelHandler) *MonitorAlertIncidentDao {
	return &MonitorAlertIncidentDao{
		group:    "default",
		table:    "monitor_alert_incident",
		columns:  monitorAlertIncidentColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *MonitorAlertIncidentDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *MonitorAlertIncidentDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *MonitorAlertIncidentDao) Columns() MonitorAlertIncidentColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *MonitorAlertIncidentDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *MonitorAlertIncidentDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *MonitorAlertIncidentDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
