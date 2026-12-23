package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	monitorapi "vogo/api/admin/monitor"
)

// MetricsReq 查一台 Server 节点的资源情况。instanceId 是列表里这台节点的实例标识：节点号被新进程接手后不返回别人的数据。
type MetricsReq struct {
	g.Meta     `path:"/nodes/metrics" method:"get" tags:"Server中心" summary:"Server 节点的资源情况"`
	NodeId     int64  `json:"nodeId" v:"between:0,1023#monitor.server_node_not_found"`
	InstanceId string `json:"instanceId" v:"required|max-length:128#monitor.server_node_not_found|monitor.server_node_not_found"`
	monitorapi.MonitorRangeParams
}

// MetricsRes 是最近一条样本和趋势；每台 Server 每分钟采一次自己的样本。
type MetricsRes struct {
	Range string `json:"range"`
	// Latest 是最近一条样本；这台节点还没有样本时为空，items 也为空。
	Latest *MetricsSample `json:"latest"`
	Items  []MetricsPoint `json:"items"`
	// Stale 为 true 表示节点不在线，或者最近一条样本已经过去太久。
	Stale bool `json:"stale"`
	// Disks 是所在机器的磁盘分区，按挂载点排序；DisksAt 是采集时间，还没采到过时为空。
	Disks   []DiskItem `json:"disks"`
	DisksAt string     `json:"disksAt"`
}

// DiskItem 是一个磁盘分区，大小是字节数。
type DiskItem struct {
	MountPoint  string  `json:"mountPoint"`
	Device      string  `json:"device"`
	FSType      string  `json:"fsType"`
	Total       int64   `json:"total"`
	Used        int64   `json:"used"`
	UsedPercent float64 `json:"usedPercent"`
	Own         bool    `json:"own" dc:"程序目录在这个分区上"`
}

// MetricsSample 是一条样本：available 为 false 表示有的项没采到，原因在 message。
type MetricsSample struct {
	At                string  `json:"at"`
	Available         bool    `json:"available"`
	CpuPercent        float64 `json:"cpuPercent"`
	MemoryTotal       int64   `json:"memoryTotal"`
	MemoryUsed        int64   `json:"memoryUsed"`
	MemoryPercent     float64 `json:"memoryPercent"`
	DiskTotal         int64   `json:"diskTotal"`
	DiskUsed          int64   `json:"diskUsed"`
	DiskPercent       float64 `json:"diskPercent"`
	ProcessCpuPercent float64 `json:"processCpuPercent"`
	ProcessMemory     int64   `json:"processMemory"`
	Goroutines        int     `json:"goroutines"`
	DatabaseAvailable bool    `json:"databaseAvailable"`
	RedisAvailable    bool    `json:"redisAvailable"`
	Message           string  `json:"message"`
}

// MetricsPoint 是一个时间段的峰值；这一段没有采集完整的样本时各项为空。
type MetricsPoint struct {
	At                string   `json:"at"`
	CpuPercent        *float64 `json:"cpuPercent"`
	MemoryPercent     *float64 `json:"memoryPercent"`
	DiskPercent       *float64 `json:"diskPercent"`
	ProcessCpuPercent *float64 `json:"processCpuPercent"`
	ProcessMemory     *int64   `json:"processMemory"`
	Goroutines        *int     `json:"goroutines"`
}
