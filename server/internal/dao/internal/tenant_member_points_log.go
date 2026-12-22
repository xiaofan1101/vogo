// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberPointsLogDao is the data access object for the table tenant_member_points_log.
type TenantMemberPointsLogDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  TenantMemberPointsLogColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// TenantMemberPointsLogColumns defines and stores column names for the table tenant_member_points_log.
type TenantMemberPointsLogColumns struct {
	Id         string //
	TenantId   string //
	MemberId   string //
	ChangeType string //
	Points     string //
	Balance    string //
	Reason     string //
	CreatedBy  string //
	RequestId  string // 管理员积分调整的租户级幂等标识，系统积分事件无需填写
	CreatedAt  string //
}

// tenantMemberPointsLogColumns holds the columns for the table tenant_member_points_log.
var tenantMemberPointsLogColumns = TenantMemberPointsLogColumns{
	Id:         "id",
	TenantId:   "tenant_id",
	MemberId:   "member_id",
	ChangeType: "change_type",
	Points:     "points",
	Balance:    "balance",
	Reason:     "reason",
	CreatedBy:  "created_by",
	RequestId:  "request_id",
	CreatedAt:  "created_at",
}

// NewTenantMemberPointsLogDao creates and returns a new DAO object for table data access.
func NewTenantMemberPointsLogDao(handlers ...gdb.ModelHandler) *TenantMemberPointsLogDao {
	return &TenantMemberPointsLogDao{
		group:    "default",
		table:    "tenant_member_points_log",
		columns:  tenantMemberPointsLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberPointsLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberPointsLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberPointsLogDao) Columns() TenantMemberPointsLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberPointsLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberPointsLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberPointsLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
