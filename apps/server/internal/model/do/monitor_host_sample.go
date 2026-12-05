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
