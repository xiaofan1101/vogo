// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysCronDao is the data access object for the table sys_cron.
type SysCronDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SysCronColumns     // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SysCronColumns defines and stores column names for the table sys_cron.
type SysCronColumns struct {
	Id                string //
	TenantId          string //
	Name              string //
	GroupName         string //
	InvokeTarget      string //
	CronExpression    string //
	MisfirePolicy     string // 错过触发策略: 0忽略，1合并补执行一次
	Concurrent        string //
	Status            string //
	Sort              string //
	Remark            string //
	CreatedBy         string //
	UpdatedBy         string //
	DeletedBy         string //
	CreatedAt         string //
	UpdatedAt         string //
	DeletedAt         string //
	DefinitionVersion string // 任务定义版本，配置或启用状态变更后递增
	NextTriggerAt     string // 下一次计划触发时间，持久化调度依据
}

// sysCronColumns holds the columns for the table sys_cron.
var sysCronColumns = SysCronColumns{
	Id:                "id",
	TenantId:          "tenant_id",
	Name:              "name",
	GroupName:         "group_name",
	InvokeTarget:      "invoke_target",
	CronExpression:    "cron_expression",
	MisfirePolicy:     "misfire_policy",
	Concurrent:        "concurrent",
	Status:            "status",
	Sort:              "sort",
	Remark:            "remark",
	CreatedBy:         "created_by",
	UpdatedBy:         "updated_by",
	DeletedBy:         "deleted_by",
	CreatedAt:         "created_at",
	UpdatedAt:         "updated_at",
	DeletedAt:         "deleted_at",
	DefinitionVersion: "definition_version",
	NextTriggerAt:     "next_trigger_at",
}

// NewSysCronDao creates and returns a new DAO object for table data access.
func NewSysCronDao(handlers ...gdb.ModelHandler) *SysCronDao {
	return &SysCronDao{
		group:    "default",
		table:    "sys_cron",
		columns:  sysCronColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysCronDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysCronDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysCronDao) Columns() SysCronColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysCronDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysCronDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysCronDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
