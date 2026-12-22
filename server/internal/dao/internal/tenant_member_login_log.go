// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberLoginLogDao is the data access object for the table tenant_member_login_log.
type TenantMemberLoginLogDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  TenantMemberLoginLogColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// TenantMemberLoginLogColumns defines and stores column names for the table tenant_member_login_log.
type TenantMemberLoginLogColumns struct {
	Id          string //
	TenantId    string //
	MemberId    string //
	Username    string //
	Ip          string //
	UserAgent   string //
	Success     string //
	Message     string //
	CreatedAt   string //
	Location    string // 按登录 IP 解析的归属地（国家、省、市），内网地址为“内网”，解析不到时为空
	DeviceHash  string // 登录设备标识的哈希（浏览器首次登录时生成的随机标识），只在登录成功时写入，用于识别新设备登录；空表示没有设备标识
	AlertReason string // 完成登录时识别的异常原因：device 新设备，location 新地点，both 两者，空表示未触发提醒
}

// tenantMemberLoginLogColumns holds the columns for the table tenant_member_login_log.
var tenantMemberLoginLogColumns = TenantMemberLoginLogColumns{
	Id:          "id",
	TenantId:    "tenant_id",
	MemberId:    "member_id",
	Username:    "username",
	Ip:          "ip",
	UserAgent:   "user_agent",
	Success:     "success",
	Message:     "message",
	CreatedAt:   "created_at",
	Location:    "location",
	DeviceHash:  "device_hash",
	AlertReason: "alert_reason",
}

// NewTenantMemberLoginLogDao creates and returns a new DAO object for table data access.
func NewTenantMemberLoginLogDao(handlers ...gdb.ModelHandler) *TenantMemberLoginLogDao {
	return &TenantMemberLoginLogDao{
		group:    "default",
		table:    "tenant_member_login_log",
		columns:  tenantMemberLoginLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberLoginLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberLoginLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberLoginLogDao) Columns() TenantMemberLoginLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberLoginLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberLoginLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberLoginLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
