// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// MonitorHostSampleDao is the data access object for the table monitor_host_sample.
type MonitorHostSampleDao struct {
	table    string                   // table is the underlying table name of the DAO.
	group    string                   // group is the database configuration group name of the current DAO.
	columns  MonitorHostSampleColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler       // handlers for customized model modification.
}

// MonitorHostSampleColumns defines and stores column names for the table monitor_host_sample.
type MonitorHostSampleColumns struct {
	Id                   string //
	InstanceId           string //
	NodeId               string // 采样进程的 Server 节点号（server_node.node_id），节点号会被后来的进程复用，要和 instance_id 一起认
	SampledAt            string //
	Available            string //
	CpuPercent           string //
	MemoryTotal          string //
	MemoryUsed           string //
	MemoryPercent        string //
	DiskTotal            string //
	DiskUsed             string //
	DiskPercent          string //
	NetworkReceivedBytes string //
	NetworkSentBytes     string //
	ProcessCpuPercent    string //
	ProcessMemoryBytes   string //
	GoroutineNum         string //
	DatabaseAvailable    string //
	RedisAvailable       string //
	Message              string //
	TextParams           string // message 的参数：采集说明存翻译编码，读出时按查看人的语言渲染
	CreatedAt            string //
}

// monitorHostSampleColumns holds the columns for the table monitor_host_sample.
var monitorHostSampleColumns = MonitorHostSampleColumns{
	Id:                   "id",
	InstanceId:           "instance_id",
	NodeId:               "node_id",
	SampledAt:            "sampled_at",
	Available:            "available",
	CpuPercent:           "cpu_percent",
	MemoryTotal:          "memory_total",
	MemoryUsed:           "memory_used",
	MemoryPercent:        "memory_percent",
	DiskTotal:            "disk_total",
	DiskUsed:             "disk_used",
	DiskPercent:          "disk_percent",
	NetworkReceivedBytes: "network_received_bytes",
	NetworkSentBytes:     "network_sent_bytes",
	ProcessCpuPercent:    "process_cpu_percent",
	ProcessMemoryBytes:   "process_memory_bytes",
	GoroutineNum:         "goroutine_num",
	DatabaseAvailable:    "database_available",
	RedisAvailable:       "redis_available",
	Message:              "message",
	TextParams:           "text_params",
	CreatedAt:            "created_at",
}

// NewMonitorHostSampleDao creates and returns a new DAO object for table data access.
func NewMonitorHostSampleDao(handlers ...gdb.ModelHandler) *MonitorHostSampleDao {
	return &MonitorHostSampleDao{
		group:    "default",
		table:    "monitor_host_sample",
		columns:  monitorHostSampleColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *MonitorHostSampleDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *MonitorHostSampleDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *MonitorHostSampleDao) Columns() MonitorHostSampleColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *MonitorHostSampleDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *MonitorHostSampleDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *MonitorHostSampleDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
