// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentDiagnosticSample is the golang structure for table agent_diagnostic_sample.
type AgentDiagnosticSample struct {
	Id                   int64       `json:"id"                     orm:"id"                     description:""`
	TenantId             string      `json:"tenant_id"              orm:"tenant_id"              description:""`
	RuntimeEnvironmentId int64       `json:"runtime_environment_id" orm:"runtime_environment_id" description:""`
	NodeId               int64       `json:"node_id"                orm:"node_id"                description:""`
	AgentType            string      `json:"agent_type"             orm:"agent_type"             description:""`
	CollectedAt          *gtime.Time `json:"collected_at"           orm:"collected_at"           description:""`
	CpuPercent           float64     `json:"cpu_percent"            orm:"cpu_percent"            description:""`
	MemoryBytes          int64       `json:"memory_bytes"           orm:"memory_bytes"           description:""`
	HeapBytes            int64       `json:"heap_bytes"             orm:"heap_bytes"             description:""`
	DiskFreeBytes        int64       `json:"disk_free_bytes"        orm:"disk_free_bytes"        description:""`
	Goroutines           int         `json:"goroutines"             orm:"goroutines"             description:""`
	GcPauseNs            int64       `json:"gc_pause_ns"            orm:"gc_pause_ns"            description:""`
	OpenFds              int         `json:"open_fds"               orm:"open_fds"               description:""`
	RunningTasks         int         `json:"running_tasks"          orm:"running_tasks"          description:""`
	QueueDepth           int         `json:"queue_depth"            orm:"queue_depth"            description:""`
	SpoolBytes           int64       `json:"spool_bytes"            orm:"spool_bytes"            description:""`
	OutboxItems          int         `json:"outbox_items"           orm:"outbox_items"           description:""`
	DeadLetterItems      int         `json:"dead_letter_items"      orm:"dead_letter_items"      description:""`
	ReconnectCount       int64       `json:"reconnect_count"        orm:"reconnect_count"        description:""`
	WebsocketRttMs       int64       `json:"websocket_rtt_ms"       orm:"websocket_rtt_ms"       description:""`
	HandlerMetrics       *gjson.Json `json:"handler_metrics"        orm:"handler_metrics"        description:""`
	CreatedAt            *gtime.Time `json:"created_at"             orm:"created_at"             description:""`
	HostCpuPercent       float64     `json:"host_cpu_percent"       orm:"host_cpu_percent"       description:"所在机器的 CPU 使用率；cpu_percent 是 Agent 进程自己的"`
	HostMemoryTotal      int64       `json:"host_memory_total"      orm:"host_memory_total"      description:"所在机器的内存总量（字节）"`
	HostMemoryUsed       int64       `json:"host_memory_used"       orm:"host_memory_used"       description:"所在机器的已用内存（字节）"`
	HostDiskPercent      float64     `json:"host_disk_percent"      orm:"host_disk_percent"      description:"程序目录所在磁盘分区的使用率"`
}
