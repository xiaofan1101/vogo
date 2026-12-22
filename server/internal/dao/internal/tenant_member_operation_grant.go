// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberOperationGrantDao is the data access object for the table tenant_member_operation_grant.
type TenantMemberOperationGrantDao struct {
	table    string                            // table is the underlying table name of the DAO.
	group    string                            // group is the database configuration group name of the current DAO.
	columns  TenantMemberOperationGrantColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                // handlers for customized model modification.
}

// TenantMemberOperationGrantColumns defines and stores column names for the table tenant_member_operation_grant.
type TenantMemberOperationGrantColumns struct {
	Id             string //
	TenantId       string // 可信租户；ORM 显式携带并使用事务 RLS
	MemberId       string //
	SessionVersion string //
	SessionHash    string //
	ProofHash      string //
	Action         string //
	SourceKind     string //
	SourceId       string //
	TargetHash     string //
	ExpiresAt      string //
	ConsumedAt     string //
}

// tenantMemberOperationGrantColumns holds the columns for the table tenant_member_operation_grant.
var tenantMemberOperationGrantColumns = TenantMemberOperationGrantColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	MemberId:       "member_id",
	SessionVersion: "session_version",
	SessionHash:    "session_hash",
	ProofHash:      "proof_hash",
	Action:         "action",
	SourceKind:     "source_kind",
	SourceId:       "source_id",
	TargetHash:     "target_hash",
	ExpiresAt:      "expires_at",
	ConsumedAt:     "consumed_at",
}

// NewTenantMemberOperationGrantDao creates and returns a new DAO object for table data access.
func NewTenantMemberOperationGrantDao(handlers ...gdb.ModelHandler) *TenantMemberOperationGrantDao {
	return &TenantMemberOperationGrantDao{
		group:    "default",
		table:    "tenant_member_operation_grant",
		columns:  tenantMemberOperationGrantColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberOperationGrantDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberOperationGrantDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberOperationGrantDao) Columns() TenantMemberOperationGrantColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberOperationGrantDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberOperationGrantDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberOperationGrantDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
