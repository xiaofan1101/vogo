// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberSmsConfigDao is the data access object for the table tenant_member_sms_config.
type TenantMemberSmsConfigDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  TenantMemberSmsConfigColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// TenantMemberSmsConfigColumns defines and stores column names for the table tenant_member_sms_config.
type TenantMemberSmsConfigColumns struct {
	Id                    string //
	TenantId              string // 可信租户；ORM 显式携带并使用事务 RLS
	Enabled               string //
	AllowRegistration     string //
	TemplateId            string //
	ConfigVersion         string //
	SecurityVersion       string //
	AllowedPrefixes       string //
	HourLimit             string //
	DayLimit              string //
	TenantDayLimit        string //
	CodeExpireMinutes     string // 验证码有效期（分钟）；签发时写入过期时间，修改配置使旧版本验证码失效
	MaxAttempts           string // 单条验证码最多错误验证次数；配置版本必须一致
	ResendIntervalSeconds string // 同一租户同一手机号两次发送的最短间隔（秒）
	UpdatedAt             string //
}

// tenantMemberSmsConfigColumns holds the columns for the table tenant_member_sms_config.
var tenantMemberSmsConfigColumns = TenantMemberSmsConfigColumns{
	Id:                    "id",
	TenantId:              "tenant_id",
	Enabled:               "enabled",
	AllowRegistration:     "allow_registration",
	TemplateId:            "template_id",
	ConfigVersion:         "config_version",
	SecurityVersion:       "security_version",
	AllowedPrefixes:       "allowed_prefixes",
	HourLimit:             "hour_limit",
	DayLimit:              "day_limit",
	TenantDayLimit:        "tenant_day_limit",
	CodeExpireMinutes:     "code_expire_minutes",
	MaxAttempts:           "max_attempts",
	ResendIntervalSeconds: "resend_interval_seconds",
	UpdatedAt:             "updated_at",
}

// NewTenantMemberSmsConfigDao creates and returns a new DAO object for table data access.
func NewTenantMemberSmsConfigDao(handlers ...gdb.ModelHandler) *TenantMemberSmsConfigDao {
	return &TenantMemberSmsConfigDao{
		group:    "default",
		table:    "tenant_member_sms_config",
		columns:  tenantMemberSmsConfigColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberSmsConfigDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberSmsConfigDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberSmsConfigDao) Columns() TenantMemberSmsConfigColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberSmsConfigDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberSmsConfigDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberSmsConfigDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
