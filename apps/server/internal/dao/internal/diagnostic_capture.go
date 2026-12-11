// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// DiagnosticCaptureDao is the data access object for the table diagnostic_capture.
type DiagnosticCaptureDao struct {
	table    string                   // table is the underlying table name of the DAO.
	group    string                   // group is the database configuration group name of the current DAO.
	columns  DiagnosticCaptureColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler       // handlers for customized model modification.
}

// DiagnosticCaptureColumns defines and stores column names for the table diagnostic_capture.
type DiagnosticCaptureColumns struct {
	Id            string // 采集编号（雪花编号）
	TenantId      string // 所属租户；Server 实例的采集属于平台租户
	TargetType    string // 采集对象：server 是 Server 实例，agent 是本租户的 Agent
	TargetId      string // Server 实例的雪花节点号，或 Agent 节点记录编号
	TargetName    string // 发起时的对象名称，对象删除后仍可显示
	ProfileTypes  string // 所选剖析类型数组：cpu、heap、goroutine、mutex、block
	Seconds       string // CPU、锁竞争、阻塞共用的采集时长（秒）；只选快照类型时为 0
	Status        string // 状态：pending 等待领取，collecting 采集中，done 已完成，failed 失败；过了期限未完成的按超时显示
	ErrorKey      string // 失败原因编码，读出时按查看人的语言翻译
	ErrorParams   string // 失败原因编码的参数
	ErrorText     string // 采集端或 Agent 报回的失败原文
	Size          string // 打包后 zip 的字节数，最大 32 MiB
	Sha256        string // 打包后 zip 的 SHA-256 摘要
	ReceivedBytes string // Agent 回传中已收到的字节数
	NextSeq       string // Agent 回传中下一片的序号
	Deadline      string // 完成期限：等待领取、采集时长和回传余量之和
	StartedAt     string // 对象领取并开始采集的时间
	FinishedAt    string // 完成或失败的时间
	CreatedBy     string // 发起人
	CreatedAt     string //
	UpdatedAt     string //
}

// diagnosticCaptureColumns holds the columns for the table diagnostic_capture.
var diagnosticCaptureColumns = DiagnosticCaptureColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	TargetType:    "target_type",
	TargetId:      "target_id",
	TargetName:    "target_name",
	ProfileTypes:  "profile_types",
	Seconds:       "seconds",
	Status:        "status",
	ErrorKey:      "error_key",
	ErrorParams:   "error_params",
	ErrorText:     "error_text",
	Size:          "size",
	Sha256:        "sha256",
	ReceivedBytes: "received_bytes",
	NextSeq:       "next_seq",
	Deadline:      "deadline",
	StartedAt:     "started_at",
	FinishedAt:    "finished_at",
	CreatedBy:     "created_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
}

// NewDiagnosticCaptureDao creates and returns a new DAO object for table data access.
func NewDiagnosticCaptureDao(handlers ...gdb.ModelHandler) *DiagnosticCaptureDao {
	return &DiagnosticCaptureDao{
		group:    "default",
		table:    "diagnostic_capture",
		columns:  diagnosticCaptureColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *DiagnosticCaptureDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *DiagnosticCaptureDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *DiagnosticCaptureDao) Columns() DiagnosticCaptureColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *DiagnosticCaptureDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *DiagnosticCaptureDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *DiagnosticCaptureDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
