package monitor

import (
	monitorv1 "vogo/api/admin/monitor/monitor/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapServerInfoOutput(output *model.ServerInfoOutput) *monitorv1.ServerInfoRes {
	slowItems := make([]monitorv1.SlowRequestItem, 0, len(output.SlowRequests.Items))
	for _, item := range output.SlowRequests.Items {
		slowItems = append(slowItems, monitorv1.SlowRequestItem{Method: item.Method, Url: item.Url, Status: item.Status, Duration: item.Duration, Username: item.Username, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &monitorv1.ServerInfoRes{
		Os:           monitorv1.OsInfo{Hostname: output.Os.Hostname, Os: output.Os.Os, Arch: output.Os.Arch},
		Runtime:      monitorv1.RuntimeInfo{Version: output.Runtime.Version, Commit: output.Runtime.Commit, BuildTime: output.Runtime.BuildTime, GoVersion: output.Runtime.GoVersion, GoroutineNum: output.Runtime.GoroutineNum, CpuNum: output.Runtime.CpuNum, Uptime: output.Runtime.Uptime},
		Memory:       monitorv1.MemoryInfo{Alloc: output.Memory.Alloc, TotalAlloc: output.Memory.TotalAlloc, Sys: output.Memory.Sys, NumGC: output.Memory.NumGC},
		Cpu:          monitorv1.CpuInfo{Available: output.Cpu.Available, UsagePercent: output.Cpu.UsagePercent, UserSeconds: output.Cpu.UserSeconds, SystemSeconds: output.Cpu.SystemSeconds},
		Disk:         monitorv1.DiskInfo{Available: output.Disk.Available, Total: output.Disk.Total, Used: output.Disk.Used, Free: output.Disk.Free, Message: output.Disk.Message},
		Network:      monitorv1.NetworkInfo{Available: output.Network.Available, ReceivedBytes: output.Network.ReceivedBytes, SentBytes: output.Network.SentBytes, Message: output.Network.Message},
		Host:         monitorv1.HostInfo{Available: output.Host.Available, CpuPercent: output.Host.CpuPercent, MemoryTotal: output.Host.MemoryTotal, MemoryUsed: output.Host.MemoryUsed, MemoryPercent: output.Host.MemoryPercent, DiskTotal: output.Host.DiskTotal, DiskUsed: output.Host.DiskUsed, DiskFree: output.Host.DiskFree, DiskPercent: output.Host.DiskPercent, NetworkReceivedBytes: output.Host.NetworkReceivedBytes, NetworkSentBytes: output.Host.NetworkSentBytes, Uptime: output.Host.Uptime, Message: output.Host.Message},
		Process:      monitorv1.ProcessInfo{Available: output.Process.Available, CpuPercent: output.Process.CpuPercent, MemoryBytes: output.Process.MemoryBytes, HeapAlloc: output.Process.HeapAlloc, HeapSys: output.Process.HeapSys, Goroutines: output.Process.Goroutines, NumGC: output.Process.NumGC, Uptime: output.Process.Uptime, Message: output.Process.Message},
		Database:     monitorv1.DatabaseInfo{Available: output.Database.Available, OpenConnections: output.Database.OpenConnections, InUse: output.Database.InUse, Idle: output.Database.Idle, WaitCount: output.Database.WaitCount, WaitDurationMs: output.Database.WaitDurationMs, MaxOpen: output.Database.MaxOpen, Message: output.Database.Message},
		Redis:        monitorv1.RedisInfo{Available: output.Redis.Available, LatencyMs: output.Redis.LatencyMs, Message: output.Redis.Message},
		SlowRequests: monitorv1.SlowRequestInfo{Available: output.SlowRequests.Available, ThresholdMs: output.SlowRequests.ThresholdMs, Count: output.SlowRequests.Count, Items: slowItems, Message: output.SlowRequests.Message},
	}
}
