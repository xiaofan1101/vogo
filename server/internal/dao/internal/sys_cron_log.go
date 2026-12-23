// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysCronLogDao is the data access object for the table sys_cron_log.
type SysCronLogDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SysCronLogColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SysCronLogColumns defines and stores column names for the table sys_cron_log.
type SysCronLogColumns struct {
	Id                string //
	TenantId          string //
	TaskName          string //
	InvokeTarget      string //
	Status            string // 执行状态: 0运行中/1成功/2失败/3排队中/4已取消/5结果未知
	Error             string //
	TextParams        string // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	Duration          string //
	StartedAt         string //
	FinishedAt        string //
	RetryOf           string // 重试来源日志的历史引用，允许来源按保留期清理
	TaskId            string // 任务定义历史快照引用，允许任务删除后保留
	DefinitionVersion string // 领取执行所依据的任务定义版本
	TriggerKind       string // 触发方式: scheduled/manual/retry
	RequestId         string // 租户范围内唯一触发标识，防止重复排队
	ScheduledAt       string // 计划触发时刻，仅定时触发使用
	CreatedAt         string //
	LeaseOwner        string // 当前执行租约标识
	LeaseUntil        string // 当前执行租约到期时间
	TimeoutAt         string // 本次执行截止时间
	CancelRequested   string // 等待执行者观察的取消请求
	ConfirmedBy       string // 人工确认结果未知执行的用户；0 表示未人工确认
	ConfirmedAt       string //
	ConfirmRemark     string // 人工确认结果时填写的核对说明
	ServerNodeId      string // 领取本次执行的 Server 节点号（server_node.node_id），节点号会被后来的进程复用，不作强关系
}

// sysCronLogColumns holds the columns for the table sys_cron_log.
var sysCronLogColumns = SysCronLogColumns{
	Id:                "id",
	TenantId:          "tenant_id",
	TaskName:          "task_name",
	InvokeTarget:      "invoke_target",
	Status:            "status",
	Error:             "error",
	TextParams:        "text_params",
	Duration:          "duration",
	StartedAt:         "started_at",
	FinishedAt:        "finished_at",
	RetryOf:           "retry_of",
	TaskId:            "task_id",
	DefinitionVersion: "definition_version",
	TriggerKind:       "trigger_kind",
	RequestId:         "request_id",
	ScheduledAt:       "scheduled_at",
	CreatedAt:         "created_at",
	LeaseOwner:        "lease_owner",
	LeaseUntil:        "lease_until",
	TimeoutAt:         "timeout_at",
	CancelRequested:   "cancel_requested",
	ConfirmedBy:       "confirmed_by",
	ConfirmedAt:       "confirmed_at",
	ConfirmRemark:     "confirm_remark",
	ServerNodeId:      "server_node_id",
}

// NewSysCronLogDao creates and returns a new DAO object for table data access.
func NewSysCronLogDao(handlers ...gdb.ModelHandler) *SysCronLogDao {
	return &SysCronLogDao{
		group:    "default",
		table:    "sys_cron_log",
		columns:  sysCronLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysCronLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysCronLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysCronLogDao) Columns() SysCronLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysCronLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysCronLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysCronLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
