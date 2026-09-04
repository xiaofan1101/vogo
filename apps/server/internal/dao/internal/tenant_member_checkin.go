// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberCheckinDao is the data access object for the table tenant_member_checkin.
type TenantMemberCheckinDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  TenantMemberCheckinColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// TenantMemberCheckinColumns defines and stores column names for the table tenant_member_checkin.
type TenantMemberCheckinColumns struct {
	Id           string //
	TenantId     string //
	MemberId     string //
	CheckinDate  string //
	RewardPoints string //
	CreatedAt    string //
}

// tenantMemberCheckinColumns holds the columns for the table tenant_member_checkin.
var tenantMemberCheckinColumns = TenantMemberCheckinColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	MemberId:     "member_id",
	CheckinDate:  "checkin_date",
	RewardPoints: "reward_points",
	CreatedAt:    "created_at",
}

// NewTenantMemberCheckinDao creates and returns a new DAO object for table data access.
func NewTenantMemberCheckinDao(handlers ...gdb.ModelHandler) *TenantMemberCheckinDao {
	return &TenantMemberCheckinDao{
		group:    "default",
		table:    "tenant_member_checkin",
		columns:  tenantMemberCheckinColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberCheckinDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberCheckinDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberCheckinDao) Columns() TenantMemberCheckinColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberCheckinDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberCheckinDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberCheckinDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
