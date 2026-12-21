// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OpenApiUsageDailyDao is the data access object for the table open_api_usage_daily.
type OpenApiUsageDailyDao struct {
	table    string                   // table is the underlying table name of the DAO.
	group    string                   // group is the database configuration group name of the current DAO.
	columns  OpenApiUsageDailyColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler       // handlers for customized model modification.
}

// OpenApiUsageDailyColumns defines and stores column names for the table open_api_usage_daily.
type OpenApiUsageDailyColumns struct {
	Id            string //
	TenantId      string //
	StatDate      string // UTC 自然日
	AppId         string // 调用方应用，允许失联的弱引用；公开接口为 0
	ApiCode       string //
	Total         string //
	Ok            string //
	Denied        string //
	Limited       string //
	Error         string //
	DurationMsSum string //
	CreatedAt     string //
	UpdatedAt     string //
}

// openApiUsageDailyColumns holds the columns for the table open_api_usage_daily.
var openApiUsageDailyColumns = OpenApiUsageDailyColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	StatDate:      "stat_date",
	AppId:         "app_id",
	ApiCode:       "api_code",
	Total:         "total",
	Ok:            "ok",
	Denied:        "denied",
	Limited:       "limited",
	Error:         "error",
	DurationMsSum: "duration_ms_sum",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
}

// NewOpenApiUsageDailyDao creates and returns a new DAO object for table data access.
func NewOpenApiUsageDailyDao(handlers ...gdb.ModelHandler) *OpenApiUsageDailyDao {
	return &OpenApiUsageDailyDao{
		group:    "default",
		table:    "open_api_usage_daily",
		columns:  openApiUsageDailyColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OpenApiUsageDailyDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OpenApiUsageDailyDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OpenApiUsageDailyDao) Columns() OpenApiUsageDailyColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OpenApiUsageDailyDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OpenApiUsageDailyDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OpenApiUsageDailyDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
