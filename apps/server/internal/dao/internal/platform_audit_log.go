// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// PlatformAuditLogDao is the data access object for the table platform_audit_log.
type PlatformAuditLogDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  PlatformAuditLogColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// PlatformAuditLogColumns defines and stores column names for the table platform_audit_log.
type PlatformAuditLogColumns struct {
	Id         string //
	Module     string //
	Action     string //
	TargetId   string //
	ActorId    string //
	ActorName  string //
	TraceId    string //
	BeforeData string //
	AfterData  string //
	CreatedAt  string //
}

// platformAuditLogColumns holds the columns for the table platform_audit_log.
var platformAuditLogColumns = PlatformAuditLogColumns{
	Id:         "id",
	Module:     "module",
	Action:     "action",
	TargetId:   "target_id",
	ActorId:    "actor_id",
	ActorName:  "actor_name",
	TraceId:    "trace_id",
	BeforeData: "before_data",
	AfterData:  "after_data",
	CreatedAt:  "created_at",
}

// NewPlatformAuditLogDao creates and returns a new DAO object for table data access.
func NewPlatformAuditLogDao(handlers ...gdb.ModelHandler) *PlatformAuditLogDao {
	return &PlatformAuditLogDao{
		group:    "default",
		table:    "platform_audit_log",
		columns:  platformAuditLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *PlatformAuditLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *PlatformAuditLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *PlatformAuditLogDao) Columns() PlatformAuditLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *PlatformAuditLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *PlatformAuditLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *PlatformAuditLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
