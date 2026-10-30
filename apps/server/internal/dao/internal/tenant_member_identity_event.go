// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberIdentityEventDao is the data access object for the table tenant_member_identity_event.
type TenantMemberIdentityEventDao struct {
	table    string                           // table is the underlying table name of the DAO.
	group    string                           // group is the database configuration group name of the current DAO.
	columns  TenantMemberIdentityEventColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler               // handlers for customized model modification.
}

// TenantMemberIdentityEventColumns defines and stores column names for the table tenant_member_identity_event.
type TenantMemberIdentityEventColumns struct {
	Id         string //
	TenantId   string // 可信租户；ORM 显式携带并使用事务 RLS
	MemberId   string //
	IdentityId string //
	Provider   string //
	Action     string //
	ResultCode string //
	TraceId    string //
	EventAt    string // 经供应商签名验证的事件时间；撤销时间水位使用，普通审计允许为空
	CreatedAt  string //
}

// tenantMemberIdentityEventColumns holds the columns for the table tenant_member_identity_event.
var tenantMemberIdentityEventColumns = TenantMemberIdentityEventColumns{
	Id:         "id",
	TenantId:   "tenant_id",
	MemberId:   "member_id",
	IdentityId: "identity_id",
	Provider:   "provider",
	Action:     "action",
	ResultCode: "result_code",
	TraceId:    "trace_id",
	EventAt:    "event_at",
	CreatedAt:  "created_at",
}

// NewTenantMemberIdentityEventDao creates and returns a new DAO object for table data access.
func NewTenantMemberIdentityEventDao(handlers ...gdb.ModelHandler) *TenantMemberIdentityEventDao {
	return &TenantMemberIdentityEventDao{
		group:    "default",
		table:    "tenant_member_identity_event",
		columns:  tenantMemberIdentityEventColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberIdentityEventDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberIdentityEventDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberIdentityEventDao) Columns() TenantMemberIdentityEventColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberIdentityEventDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberIdentityEventDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberIdentityEventDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
