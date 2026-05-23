package monitor

import "github.com/gogf/gf/v2/frame/g"

// ServerInfoReq 获取服务器信息请求
type ServerInfoReq struct {
	g.Meta `path:"/info" method:"get" tags:"服务监控" summary:"获取服务器信息"`
}

// ServerInfoRes 服务器信息响应
type ServerInfoRes struct {
	Os      OsInfo      `json:"os"`
	Runtime RuntimeInfo `json:"runtime"`
	Memory  MemoryInfo  `json:"memory"`
}

// OsInfo 操作系统信息
type OsInfo struct {
	Hostname string `json:"hostname"`
	Os       string `json:"os"`
	Arch     string `json:"arch"`
}

// RuntimeInfo 运行时信息
type RuntimeInfo struct {
	GoVersion    string `json:"goVersion"`
	GoroutineNum int    `json:"goroutineNum"`
	CpuNum       int    `json:"cpuNum"`
	Uptime       int64  `json:"uptime"`
}

// MemoryInfo 内存信息
type MemoryInfo struct {
	Alloc      uint64 `json:"alloc"`
	TotalAlloc uint64 `json:"totalAlloc"`
	Sys        uint64 `json:"sys"`
	NumGC      uint32 `json:"numGC"`
}
