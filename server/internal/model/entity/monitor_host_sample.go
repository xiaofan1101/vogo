// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorHostSample is the golang structure for table monitor_host_sample.
type MonitorHostSample struct {
	Id                   int64       `json:"id"                     orm:"id"                     description:""`
	InstanceId           string      `json:"instance_id"            orm:"instance_id"            description:""`
	NodeId               int         `json:"node_id"                orm:"node_id"                description:"采样进程的 Server 节点号（server_node.node_id），节点号会被后来的进程复用，要和 instance_id 一起认"`
	SampledAt            *gtime.Time `json:"sampled_at"             orm:"sampled_at"             description:""`
	Available            bool        `json:"available"              orm:"available"              description:""`
	CpuPercent           float64     `json:"cpu_percent"            orm:"cpu_percent"            description:""`
	MemoryTotal          int64       `json:"memory_total"           orm:"memory_total"           description:""`
	MemoryUsed           int64       `json:"memory_used"            orm:"memory_used"            description:""`
	MemoryPercent        float64     `json:"memory_percent"         orm:"memory_percent"         description:""`
	DiskTotal            int64       `json:"disk_total"             orm:"disk_total"             description:""`
	DiskUsed             int64       `json:"disk_used"              orm:"disk_used"              description:""`
	DiskPercent          float64     `json:"disk_percent"           orm:"disk_percent"           description:""`
	NetworkReceivedBytes int64       `json:"network_received_bytes" orm:"network_received_bytes" description:""`
	NetworkSentBytes     int64       `json:"network_sent_bytes"     orm:"network_sent_bytes"     description:""`
	ProcessCpuPercent    float64     `json:"process_cpu_percent"    orm:"process_cpu_percent"    description:""`
	ProcessMemoryBytes   int64       `json:"process_memory_bytes"   orm:"process_memory_bytes"   description:""`
	GoroutineNum         int         `json:"goroutine_num"          orm:"goroutine_num"          description:""`
	DatabaseAvailable    bool        `json:"database_available"     orm:"database_available"     description:""`
	RedisAvailable       bool        `json:"redis_available"        orm:"redis_available"        description:""`
	Message              string      `json:"message"                orm:"message"                description:""`
	TextParams           *gjson.Json `json:"text_params"            orm:"text_params"            description:"message 的参数：采集说明存翻译编码，读出时按查看人的语言渲染"`
	CreatedAt            *gtime.Time `json:"created_at"             orm:"created_at"             description:""`
}
