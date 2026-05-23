// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysDataIntegrationFieldTemplateDao is the data access object for the table sys_data_integration_field_template.
type SysDataIntegrationFieldTemplateDao struct {
	table    string                                 // table is the underlying table name of the DAO.
	group    string                                 // group is the database configuration group name of the current DAO.
	columns  SysDataIntegrationFieldTemplateColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                     // handlers for customized model modification.
}

// SysDataIntegrationFieldTemplateColumns defines and stores column names for the table sys_data_integration_field_template.
type SysDataIntegrationFieldTemplateColumns struct {
	Id        string //
	TenantId  string //
	Scope     string //
	EventType string //
	Title     string //
	Fields    string //
	Examples  string //
	Status    string //
	Remark    string //
	CreatedBy string //
	UpdatedBy string //
	DeletedBy string //
	CreatedAt string //
	UpdatedAt string //
	DeletedAt string //
}

// sysDataIntegrationFieldTemplateColumns holds the columns for the table sys_data_integration_field_template.
var sysDataIntegrationFieldTemplateColumns = SysDataIntegrationFieldTemplateColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Scope:     "scope",
	EventType: "event_type",
	Title:     "title",
	Fields:    "fields",
	Examples:  "examples",
	Status:    "status",
	Remark:    "remark",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	DeletedBy: "deleted_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
	DeletedAt: "deleted_at",
}

// NewSysDataIntegrationFieldTemplateDao creates and returns a new DAO object for table data access.
func NewSysDataIntegrationFieldTemplateDao(handlers ...gdb.ModelHandler) *SysDataIntegrationFieldTemplateDao {
	return &SysDataIntegrationFieldTemplateDao{
		group:    "default",
		table:    "sys_data_integration_field_template",
		columns:  sysDataIntegrationFieldTemplateColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysDataIntegrationFieldTemplateDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysDataIntegrationFieldTemplateDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysDataIntegrationFieldTemplateDao) Columns() SysDataIntegrationFieldTemplateColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysDataIntegrationFieldTemplateDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysDataIntegrationFieldTemplateDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysDataIntegrationFieldTemplateDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
