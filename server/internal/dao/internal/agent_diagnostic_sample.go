// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AgentDiagnosticSampleDao is the data access object for the table agent_diagnostic_sample.
type AgentDiagnosticSampleDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  AgentDiagnosticSampleColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// AgentDiagnosticSampleColumns defines and stores column names for the table agent_diagnostic_sample.
type AgentDiagnosticSampleColumns struct {
	Id                   string //
	TenantId             string //
	RuntimeEnvironmentId string //
	NodeId               string //
	AgentType            string //
	CollectedAt          string //
	CpuPercent           string //
	MemoryBytes          string //
	HeapBytes            string //
	DiskFreeBytes        string //
	Goroutines           string //
	GcPauseNs            string //
	OpenFds              string //
	RunningTasks         string //
	QueueDepth           string //
	SpoolBytes           string //
	OutboxItems          string //
	DeadLetterItems      string //
	ReconnectCount       string //
	WebsocketRttMs       string //
	HandlerMetrics       string //
	CreatedAt            string //
	HostCpuPercent       string // 所在机器的 CPU 使用率；cpu_percent 是 Agent 进程自己的
	HostMemoryTotal      string // 所在机器的内存总量（字节）
	HostMemoryUsed       string // 所在机器的已用内存（字节）
	HostDiskPercent      string // 程序目录所在磁盘分区的使用率
}

// agentDiagnosticSampleColumns holds the columns for the table agent_diagnostic_sample.
var agentDiagnosticSampleColumns = AgentDiagnosticSampleColumns{
	Id:                   "id",
	TenantId:             "tenant_id",
	RuntimeEnvironmentId: "runtime_environment_id",
	NodeId:               "node_id",
	AgentType:            "agent_type",
	CollectedAt:          "collected_at",
	CpuPercent:           "cpu_percent",
	MemoryBytes:          "memory_bytes",
	HeapBytes:            "heap_bytes",
	DiskFreeBytes:        "disk_free_bytes",
	Goroutines:           "goroutines",
	GcPauseNs:            "gc_pause_ns",
	OpenFds:              "open_fds",
	RunningTasks:         "running_tasks",
	QueueDepth:           "queue_depth",
	SpoolBytes:           "spool_bytes",
	OutboxItems:          "outbox_items",
	DeadLetterItems:      "dead_letter_items",
	ReconnectCount:       "reconnect_count",
	WebsocketRttMs:       "websocket_rtt_ms",
	HandlerMetrics:       "handler_metrics",
	CreatedAt:            "created_at",
	HostCpuPercent:       "host_cpu_percent",
	HostMemoryTotal:      "host_memory_total",
	HostMemoryUsed:       "host_memory_used",
	HostDiskPercent:      "host_disk_percent",
}

// NewAgentDiagnosticSampleDao creates and returns a new DAO object for table data access.
func NewAgentDiagnosticSampleDao(handlers ...gdb.ModelHandler) *AgentDiagnosticSampleDao {
	return &AgentDiagnosticSampleDao{
		group:    "default",
		table:    "agent_diagnostic_sample",
		columns:  agentDiagnosticSampleColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AgentDiagnosticSampleDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AgentDiagnosticSampleDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AgentDiagnosticSampleDao) Columns() AgentDiagnosticSampleColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AgentDiagnosticSampleDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AgentDiagnosticSampleDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AgentDiagnosticSampleDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
