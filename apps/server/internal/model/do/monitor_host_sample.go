// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorHostSample is the golang structure of table monitor_host_sample for DAO operations like Where/Data.
type MonitorHostSample struct {
	g.Meta               `orm:"table:monitor_host_sample, do:true"`
	Id                   any         //
	InstanceId           any         //
	NodeId               any         // 采样进程的 Server 节点号（server_node.node_id），节点号会被后来的进程复用，要和 instance_id 一起认
	SampledAt            *gtime.Time //
	Available            any         //
	CpuPercent           any         //
	MemoryTotal          any         //
	MemoryUsed           any         //
	MemoryPercent        any         //
	DiskTotal            any         //
	DiskUsed             any         //
	DiskPercent          any         //
	NetworkReceivedBytes any         //
	NetworkSentBytes     any         //
	ProcessCpuPercent    any         //
	ProcessMemoryBytes   any         //
	GoroutineNum         any         //
	DatabaseAvailable    any         //
	RedisAvailable       any         //
	Message              any         //
	TextParams           *gjson.Json // message 的参数：采集说明存翻译编码，读出时按查看人的语言渲染
	CreatedAt            *gtime.Time //
}
