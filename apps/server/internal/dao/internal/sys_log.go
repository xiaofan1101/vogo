// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysLogDao is the data access object for the table sys_log.
type SysLogDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SysLogColumns      // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SysLogColumns defines and stores column names for the table sys_log.
type SysLogColumns struct {
	Id           string //
	TenantId     string //
	Title        string // 操作标题的翻译编码，读出时按查看人的语言渲染
	TextParams   string // 标题的参数（模块、操作），与标题编码一起渲染
	Method       string //
	Url          string //
	Ip           string //
	UserAgent    string //
	RequestBody  string //
	ResponseBody string //
	ChangeDetail string // 变更前后：业务交给本次请求的变更列表（对象类型、编号、动作、改前、改后），请求成功时由操作日志中间件写入；空数组表示没有
	TargetType   string // 操作对象类型：第一条变更的对象类型（如 tenant、role），没有变更时为空
	TargetIds    string // 操作对象编号列表：本次请求变更的全部对象编号，按操作对象查询用；空数组表示没有
	TraceId      string // 请求的链路编号，与服务器日志对照用
	FinishedAt   string // 请求结束、结果写好的时间；为空表示结果待确认。日志外发按它推进进度
	Status       string //
	Duration     string //
	UserId       string //
	Username     string //
	CreatedAt    string //
}

// sysLogColumns holds the columns for the table sys_log.
var sysLogColumns = SysLogColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	Title:        "title",
	TextParams:   "text_params",
	Method:       "method",
	Url:          "url",
	Ip:           "ip",
	UserAgent:    "user_agent",
	RequestBody:  "request_body",
	ResponseBody: "response_body",
	ChangeDetail: "change_detail",
	TargetType:   "target_type",
	TargetIds:    "target_ids",
	TraceId:      "trace_id",
	FinishedAt:   "finished_at",
	Status:       "status",
	Duration:     "duration",
	UserId:       "user_id",
	Username:     "username",
	CreatedAt:    "created_at",
}

// NewSysLogDao creates and returns a new DAO object for table data access.
func NewSysLogDao(handlers ...gdb.ModelHandler) *SysLogDao {
	return &SysLogDao{
		group:    "default",
		table:    "sys_log",
		columns:  sysLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysLogDao) Columns() SysLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
