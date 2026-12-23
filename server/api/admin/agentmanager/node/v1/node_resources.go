package v1

import "github.com/gogf/gf/v2/frame/g"

type ResourcesReq struct {
	g.Meta `path:"/nodes/resources" method:"get" tags:"Agent 管理" summary:"Agent 节点的资源情况"`
	Id     int64  `json:"id,string" v:"required|min:1#recycle.record_id_invalid|recycle.record_id_invalid"`
	Range  string `json:"range" d:"24h" v:"in:1h,24h,7d,30d#monitor.range_invalid"`
}

// ResourcesRes 是节点最近一次上报的数字和趋势，取不到的项为空；从来没有上报过时 collectedAt 为空。
type ResourcesRes struct {
	Range             string           `json:"range"`
	Points            []ResourcesPoint `json:"points" dc:"趋势，每个时间段一个点"`
	CollectedAt       string           `json:"collectedAt"`
	Stale             bool             `json:"stale" dc:"节点不在线，或者最近一次上报已经过去太久"`
	HostCpuPercent    *float64         `json:"hostCpuPercent" dc:"所在机器的 CPU 使用率"`
	HostMemoryTotal   *int64           `json:"hostMemoryTotal,string" dc:"所在机器的内存总量（字节）"`
	HostMemoryUsed    *int64           `json:"hostMemoryUsed,string" dc:"所在机器的已用内存（字节）"`
	ProcessCpuPercent *float64         `json:"processCpuPercent" dc:"Agent 进程的 CPU 使用率"`
	ProcessMemory     *int64           `json:"processMemory,string" dc:"Agent 进程的内存（字节）"`
	Disks             []DiskItem       `json:"disks" dc:"所在机器的磁盘分区，按挂载点排序"`
	DisksAt           string           `json:"disksAt" dc:"磁盘分区的采集时间，还没采到过时为空"`
}

// DiskItem 是一个磁盘分区，大小是字节数。
type DiskItem struct {
	MountPoint  string  `json:"mountPoint"`
	Device      string  `json:"device"`
	FSType      string  `json:"fsType"`
	Total       int64   `json:"total,string"`
	Used        int64   `json:"used,string"`
	UsedPercent float64 `json:"usedPercent"`
	Own         bool    `json:"own" dc:"程序目录在这个分区上"`
}

// ResourcesPoint 是一个时间段的峰值；这一段没有采到的指标为空。
type ResourcesPoint struct {
	At                string   `json:"at"`
	HostCpuPercent    *float64 `json:"hostCpuPercent" dc:"所在机器的 CPU 使用率"`
	HostMemoryPercent *float64 `json:"hostMemoryPercent" dc:"所在机器的内存使用率"`
	HostDiskPercent   *float64 `json:"hostDiskPercent" dc:"程序目录所在磁盘分区的使用率"`
	ProcessCpuPercent *float64 `json:"processCpuPercent" dc:"Agent 进程的 CPU 使用率"`
	ProcessMemory     *int64   `json:"processMemory,string" dc:"Agent 进程的内存（字节）"`
	Goroutines        *int     `json:"goroutines"`
}
