// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysLoginLogDao is the data access object for the table sys_login_log.
type SysLoginLogDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SysLoginLogColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SysLoginLogColumns defines and stores column names for the table sys_login_log.
type SysLoginLogColumns struct {
	Id          string //
	TenantId    string //
	UserId      string // 登录账号 ID：登录时对应到本地账号才写入，否则为 0；弱关系，账号删除后日志保留。“仅本人”数据范围按它过滤，不按会被修改的用户名
	Username    string //
	Ip          string //
	Location    string //
	Browser     string //
	Os          string //
	Status      string //
	Msg         string //
	LoginTime   string //
	DeviceHash  string // 登录设备标识的哈希（浏览器首次登录时生成的随机标识），只在登录成功时写入，用于识别新设备登录；空表示没有设备标识
	AlertReason string // 完成登录时识别的异常原因：device 新设备，location 新地点，both 两者，空表示未触发提醒
}

// sysLoginLogColumns holds the columns for the table sys_login_log.
var sysLoginLogColumns = SysLoginLogColumns{
	Id:          "id",
	TenantId:    "tenant_id",
	UserId:      "user_id",
	Username:    "username",
	Ip:          "ip",
	Location:    "location",
	Browser:     "browser",
	Os:          "os",
	Status:      "status",
	Msg:         "msg",
	LoginTime:   "login_time",
	DeviceHash:  "device_hash",
	AlertReason: "alert_reason",
}

// NewSysLoginLogDao creates and returns a new DAO object for table data access.
func NewSysLoginLogDao(handlers ...gdb.ModelHandler) *SysLoginLogDao {
	return &SysLoginLogDao{
		group:    "default",
		table:    "sys_login_log",
		columns:  sysLoginLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysLoginLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysLoginLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysLoginLogDao) Columns() SysLoginLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysLoginLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysLoginLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysLoginLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
