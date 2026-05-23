package service

import (
	"context"
	"os"
	"runtime"
	"time"

	v1 "vogo/api/admin/monitor"
)

type sMonitor struct {
	startTime time.Time
}

var monitorService = &sMonitor{startTime: time.Now()}

func Monitor() *sMonitor { return monitorService }

// GetServerInfo 获取服务器运行信息
func (s *sMonitor) GetServerInfo(ctx context.Context) (*v1.ServerInfoRes, error) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	hostname, _ := os.Hostname()

	return &v1.ServerInfoRes{
		Os: v1.OsInfo{
			Hostname: hostname,
			Os:       runtime.GOOS,
			Arch:     runtime.GOARCH,
		},
		Runtime: v1.RuntimeInfo{
			GoVersion:    runtime.Version(),
			GoroutineNum: runtime.NumGoroutine(),
			CpuNum:       runtime.NumCPU(),
			Uptime:       int64(time.Since(s.startTime).Seconds()),
		},
		Memory: v1.MemoryInfo{
			Alloc:      mem.Alloc / 1024 / 1024,
			TotalAlloc: mem.TotalAlloc / 1024 / 1024,
			Sys:        mem.Sys / 1024 / 1024,
			NumGC:      mem.NumGC,
		},
	}, nil
}
