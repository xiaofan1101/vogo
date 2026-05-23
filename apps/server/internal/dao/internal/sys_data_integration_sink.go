// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysDataIntegrationSinkDao is the data access object for the table sys_data_integration_sink.
type SysDataIntegrationSinkDao struct {
	table    string                        // table is the underlying table name of the DAO.
	group    string                        // group is the database configuration group name of the current DAO.
	columns  SysDataIntegrationSinkColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler            // handlers for customized model modification.
}

// SysDataIntegrationSinkColumns defines and stores column names for the table sys_data_integration_sink.
type SysDataIntegrationSinkColumns struct {
	Id        string //
	TenantId  string //
	Name      string //
	Code      string //
	SinkType  string //
	Config    string //
	Status    string //
	Remark    string //
	CreatedBy string //
	UpdatedBy string //
	DeletedBy string //
	CreatedAt string //
	UpdatedAt string //
	DeletedAt string //
}

// sysDataIntegrationSinkColumns holds the columns for the table sys_data_integration_sink.
var sysDataIntegrationSinkColumns = SysDataIntegrationSinkColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Name:      "name",
	Code:      "code",
	SinkType:  "sink_type",
	Config:    "config",
	Status:    "status",
	Remark:    "remark",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	DeletedBy: "deleted_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
	DeletedAt: "deleted_at",
}

// NewSysDataIntegrationSinkDao creates and returns a new DAO object for table data access.
func NewSysDataIntegrationSinkDao(handlers ...gdb.ModelHandler) *SysDataIntegrationSinkDao {
	return &SysDataIntegrationSinkDao{
		group:    "default",
		table:    "sys_data_integration_sink",
		columns:  sysDataIntegrationSinkColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysDataIntegrationSinkDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysDataIntegrationSinkDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysDataIntegrationSinkDao) Columns() SysDataIntegrationSinkColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysDataIntegrationSinkDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysDataIntegrationSinkDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysDataIntegrationSinkDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
