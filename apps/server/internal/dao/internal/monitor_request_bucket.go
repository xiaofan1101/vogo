// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// MonitorRequestBucketDao is the data access object for the table monitor_request_bucket.
type MonitorRequestBucketDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  MonitorRequestBucketColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// MonitorRequestBucketColumns defines and stores column names for the table monitor_request_bucket.
type MonitorRequestBucketColumns struct {
	Id              string //
	TenantId        string //
	BucketAt        string //
	Method          string //
	Route           string //
	StatusClass     string //
	RequestCount    string //
	ErrorCount      string //
	SlowCount       string //
	DurationSumMs   string //
	DurationMaxMs   string //
	DurationBuckets string //
	CreatedAt       string //
	UpdatedAt       string //
}

// monitorRequestBucketColumns holds the columns for the table monitor_request_bucket.
var monitorRequestBucketColumns = MonitorRequestBucketColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	BucketAt:        "bucket_at",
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

// NewMonitorRequestBucketDao creates and returns a new DAO object for table data access.
func NewMonitorRequestBucketDao(handlers ...gdb.ModelHandler) *MonitorRequestBucketDao {
	return &MonitorRequestBucketDao{
		group:    "default",
		table:    "monitor_request_bucket",
		columns:  monitorRequestBucketColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *MonitorRequestBucketDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *MonitorRequestBucketDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *MonitorRequestBucketDao) Columns() MonitorRequestBucketColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *MonitorRequestBucketDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *MonitorRequestBucketDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *MonitorRequestBucketDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
