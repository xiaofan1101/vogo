// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysDataIntegrationCleanTaskDao is the data access object for the table sys_data_integration_clean_task.
type SysDataIntegrationCleanTaskDao struct {
	table    string                             // table is the underlying table name of the DAO.
	group    string                             // group is the database configuration group name of the current DAO.
	columns  SysDataIntegrationCleanTaskColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                 // handlers for customized model modification.
}

// SysDataIntegrationCleanTaskColumns defines and stores column names for the table sys_data_integration_clean_task.
type SysDataIntegrationCleanTaskColumns struct {
	Id               string //
	TenantId         string //
	SourceId         string //
	Name             string //
	Code             string //
	EventType        string //
	Config           string //
	CleanEnabled     string // 是否启用数据清洗
	CleanConfig      string // 数据清洗可视化配置
	CleanErrorPolicy string // 清洗失败策略: skip=记录失败并跳过 keep_raw=输出原始数据到下游 stop_task=停止任务
	DispatchConfig   string // 清洗后多下游分发配置
	Status           string //
	Remark           string //
	CreatedBy        string //
	UpdatedBy        string //
	DeletedBy        string //
	CreatedAt        string //
	UpdatedAt        string //
	DeletedAt        string //
}

// sysDataIntegrationCleanTaskColumns holds the columns for the table sys_data_integration_clean_task.
var sysDataIntegrationCleanTaskColumns = SysDataIntegrationCleanTaskColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	SourceId:         "source_id",
	Name:             "name",
	Code:             "code",
	EventType:        "event_type",
	Config:           "config",
	CleanEnabled:     "clean_enabled",
	CleanConfig:      "clean_config",
	CleanErrorPolicy: "clean_error_policy",
	DispatchConfig:   "dispatch_config",
	Status:           "status",
	Remark:           "remark",
	CreatedBy:        "created_by",
	UpdatedBy:        "updated_by",
	DeletedBy:        "deleted_by",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
	DeletedAt:        "deleted_at",
}

// NewSysDataIntegrationCleanTaskDao creates and returns a new DAO object for table data access.
func NewSysDataIntegrationCleanTaskDao(handlers ...gdb.ModelHandler) *SysDataIntegrationCleanTaskDao {
	return &SysDataIntegrationCleanTaskDao{
		group:    "default",
		table:    "sys_data_integration_clean_task",
		columns:  sysDataIntegrationCleanTaskColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysDataIntegrationCleanTaskDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysDataIntegrationCleanTaskDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysDataIntegrationCleanTaskDao) Columns() SysDataIntegrationCleanTaskColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysDataIntegrationCleanTaskDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysDataIntegrationCleanTaskDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysDataIntegrationCleanTaskDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
