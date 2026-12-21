// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysLoginDailyDao is the data access object for the table sys_login_daily.
type SysLoginDailyDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  SysLoginDailyColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// SysLoginDailyColumns defines and stores column names for the table sys_login_daily.
type SysLoginDailyColumns struct {
	TenantId   string //
	StatDate   string // 统计日期（数据库时区的一天，和工作台的日界线一致）；没有登录的日子也有一行（0），用来认出这一天已经汇总
	LoginCount string // 这一天的登录日志条数（成功和失败都算）
	CreatedAt  string //
	UpdatedAt  string //
}

// sysLoginDailyColumns holds the columns for the table sys_login_daily.
var sysLoginDailyColumns = SysLoginDailyColumns{
	TenantId:   "tenant_id",
	StatDate:   "stat_date",
	LoginCount: "login_count",
	CreatedAt:  "created_at",
	UpdatedAt:  "updated_at",
}

// NewSysLoginDailyDao creates and returns a new DAO object for table data access.
func NewSysLoginDailyDao(handlers ...gdb.ModelHandler) *SysLoginDailyDao {
	return &SysLoginDailyDao{
		group:    "default",
		table:    "sys_login_daily",
		columns:  sysLoginDailyColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysLoginDailyDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysLoginDailyDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysLoginDailyDao) Columns() SysLoginDailyColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysLoginDailyDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysLoginDailyDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysLoginDailyDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
