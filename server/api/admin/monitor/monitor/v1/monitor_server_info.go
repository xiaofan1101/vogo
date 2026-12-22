package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ServerInfoReq 获取服务器信息请求
type ServerInfoReq struct {
	g.Meta `path:"/info" method:"get" tags:"服务监控" summary:"获取服务器信息" transaction:"service"`
}

// ServerInfoRes 服务器信息响应
type ServerInfoRes struct {
	Os           OsInfo          `json:"os"`
	Runtime      RuntimeInfo     `json:"runtime"`
	Memory       MemoryInfo      `json:"memory"`
	Cpu          CpuInfo         `json:"cpu"`
	Disk         DiskInfo        `json:"disk"`
	Network      NetworkInfo     `json:"network"`
	Host         HostInfo        `json:"host"`
	Process      ProcessInfo     `json:"process"`
	Database     DatabaseInfo    `json:"database"`
	Redis        RedisInfo       `json:"redis"`
	SlowRequests SlowRequestInfo `json:"slowRequests"`
}
