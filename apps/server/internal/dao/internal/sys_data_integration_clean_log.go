// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysDataIntegrationCleanLogDao is the data access object for the table sys_data_integration_clean_log.
type SysDataIntegrationCleanLogDao struct {
	table    string                            // table is the underlying table name of the DAO.
	group    string                            // group is the database configuration group name of the current DAO.
	columns  SysDataIntegrationCleanLogColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                // handlers for customized model modification.
}

// SysDataIntegrationCleanLogColumns defines and stores column names for the table sys_data_integration_clean_log.
type SysDataIntegrationCleanLogColumns struct {
	Id             string //
	TenantId       string //
	SourceId       string //
	SourceCode     string //
	EventType      string //
	Payload        string //
	Decision       string //
	MatchedRuleIds string //
	Status         string //
	Error          string //
	CreatedAt      string //
}

// sysDataIntegrationCleanLogColumns holds the columns for the table sys_data_integration_clean_log.
var sysDataIntegrationCleanLogColumns = SysDataIntegrationCleanLogColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	SourceId:       "source_id",
	SourceCode:     "source_code",
	EventType:      "event_type",
	Payload:        "payload",
	Decision:       "decision",
	MatchedRuleIds: "matched_rule_ids",
	Status:         "status",
	Error:          "error",
	CreatedAt:      "created_at",
}

// NewSysDataIntegrationCleanLogDao creates and returns a new DAO object for table data access.
func NewSysDataIntegrationCleanLogDao(handlers ...gdb.ModelHandler) *SysDataIntegrationCleanLogDao {
	return &SysDataIntegrationCleanLogDao{
		group:    "default",
		table:    "sys_data_integration_clean_log",
		columns:  sysDataIntegrationCleanLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysDataIntegrationCleanLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysDataIntegrationCleanLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysDataIntegrationCleanLogDao) Columns() SysDataIntegrationCleanLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysDataIntegrationCleanLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysDataIntegrationCleanLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysDataIntegrationCleanLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
