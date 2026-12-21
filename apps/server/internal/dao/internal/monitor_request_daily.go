// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// MonitorRequestDailyDao is the data access object for the table monitor_request_daily.
type MonitorRequestDailyDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  MonitorRequestDailyColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// MonitorRequestDailyColumns defines and stores column names for the table monitor_request_daily.
type MonitorRequestDailyColumns struct {
	TenantId        string //
	StatDate        string // 统计日期（UTC 的一天）
	Method          string // HTTP 方法；这一天的合计行为空
	Route           string // 标准化路由；这一天的合计行为空。每个汇总过的日子都有一行合计（没有请求时各项为 0），用来认出这一天已经汇总
	StatusClass     string // 状态类别 2xx、3xx、4xx、5xx；这一天的合计行为空
	RequestCount    string //
	ErrorCount      string //
	SlowCount       string //
	DurationSumMs   string //
	DurationMaxMs   string //
	DurationBuckets string // 耗时分布，各档的请求数，档位同一分钟聚合桶
	CreatedAt       string //
	UpdatedAt       string //
}

// monitorRequestDailyColumns holds the columns for the table monitor_request_daily.
var monitorRequestDailyColumns = MonitorRequestDailyColumns{
	TenantId:        "tenant_id",
	StatDate:        "stat_date",
	Method:          "method",
	Route:           "route",
	StatusClass:     "status_class",
	RequestCount:    "request_count",
	ErrorCount:      "error_count",
	SlowCount:       "slow_count",
	DurationSumMs:   "duration_sum_ms",
	DurationMaxMs:   "duration_max_ms",
	DurationBuckets: "duration_buckets",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
}

// NewMonitorRequestDailyDao creates and returns a new DAO object for table data access.
func NewMonitorRequestDailyDao(handlers ...gdb.ModelHandler) *MonitorRequestDailyDao {
	return &MonitorRequestDailyDao{
		group:    "default",
		table:    "monitor_request_daily",
		columns:  monitorRequestDailyColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *MonitorRequestDailyDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *MonitorRequestDailyDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *MonitorRequestDailyDao) Columns() MonitorRequestDailyColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *MonitorRequestDailyDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *MonitorRequestDailyDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *MonitorRequestDailyDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
