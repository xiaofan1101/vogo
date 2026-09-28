package monitor

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility"
)

type monitorHostSnapshot struct {
	InstanceId string
	SampledAt  time.Time
	Host       model.HostInfo
	Process    model.ProcessInfo
	Database   model.DatabaseInfo
	Redis      model.RedisInfo
}

func monitorAvailability(messages []string) (bool, string) {
	clean := make([]string, 0, len(messages))
	for _, message := range messages {
		if message = strings.TrimSpace(message); message != "" {
			clean = append(clean, message)
		}
	}
	return len(clean) == 0, strings.Join(clean, "；")
}

func collectMonitorHostSnapshot(ctx context.Context, includeDependencies bool) monitorHostSnapshot {
	hostname, _ := os.Hostname()
	instanceId := strings.TrimSpace(systemconfig.Config().RuntimeStringForTenant(ctx, "default", "monitor.instanceId", hostname))
	if instanceId == "" {
		instanceId = "vogo"
	}
	snapshot := monitorHostSnapshot{InstanceId: instanceId, SampledAt: time.Now().UTC()}
	var hostErrors []string

	if percentages, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(percentages) > 0 {
		snapshot.Host.CpuPercent = percentages[0]
	} else if err != nil {
		hostErrors = append(hostErrors, "CPU 信息不可用")
	}
	if memory, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		snapshot.Host.MemoryTotal = memory.Total
		snapshot.Host.MemoryUsed = memory.Used
		snapshot.Host.MemoryPercent = memory.UsedPercent
	} else {
		hostErrors = append(hostErrors, "内存信息不可用")
	}
	if usage, err := disk.UsageWithContext(ctx, "."); err == nil {
		snapshot.Host.DiskTotal = usage.Total
		snapshot.Host.DiskUsed = usage.Used
		snapshot.Host.DiskFree = usage.Free
		snapshot.Host.DiskPercent = usage.UsedPercent
	} else {
		hostErrors = append(hostErrors, "磁盘信息不可用")
	}
	if counters, err := gnet.IOCountersWithContext(ctx, false); err == nil && len(counters) > 0 {
		snapshot.Host.NetworkReceivedBytes = counters[0].BytesRecv
		snapshot.Host.NetworkSentBytes = counters[0].BytesSent
	} else if err != nil {
		hostErrors = append(hostErrors, "网络信息不可用")
	}
	if uptime, err := host.UptimeWithContext(ctx); err == nil {
		snapshot.Host.Uptime = uptime
	}
	snapshot.Host.Available, snapshot.Host.Message = monitorAvailability(hostErrors)

	var runtimeMemory runtime.MemStats
	runtime.ReadMemStats(&runtimeMemory)
	snapshot.Process = model.ProcessInfo{
		HeapAlloc:  runtimeMemory.Alloc,
		HeapSys:    runtimeMemory.Sys,
		Goroutines: runtime.NumGoroutine(),
		NumGC:      runtimeMemory.NumGC,
		Uptime:     int64(time.Since(monitorService.startTime).Seconds()),
	}
	if current, err := process.NewProcess(int32(os.Getpid())); err == nil {
		var processErrors []string
		if percent, err := current.PercentWithContext(ctx, 0); err == nil {
			snapshot.Process.CpuPercent = percent
		} else {
			processErrors = append(processErrors, "进程 CPU 信息不可用")
		}
		if info, err := current.MemoryInfoWithContext(ctx); err == nil {
			snapshot.Process.MemoryBytes = info.RSS
		} else {
			processErrors = append(processErrors, "进程内存信息不可用")
		}
		snapshot.Process.Available, snapshot.Process.Message = monitorAvailability(processErrors)
	} else {
		snapshot.Process.Message = "进程信息不可用"
	}

	if includeDependencies {
		databaseHealthy := false
		if _, err := g.DB().Ctx(ctx).GetValue(ctx, "SELECT 1"); err == nil {
			databaseHealthy = true
		}
		snapshot.Database = buildDatabaseInfo(ctx, databaseHealthy)
		snapshot.Redis = buildRedisInfo(ctx)
	}
	return snapshot
}

// CollectHostSamples collects and stores one global sample for this Server instance.
func (s *sMonitor) CollectHostSamples(ctx context.Context) error {
	snapshot := collectMonitorHostSnapshot(ctx, true)
	message := strings.TrimSpace(strings.Join([]string{snapshot.Host.Message, snapshot.Process.Message}, "；"))
	_, err := g.DB().Ctx(ctx).Model("public." + dao.MonitorHostSample.Table()).Data(do.MonitorHostSample{
		Id:                   utility.GenID(),
		InstanceId:           snapshot.InstanceId,
		SampledAt:            gtime.NewFromTime(snapshot.SampledAt),
		Available:            snapshot.Host.Available && snapshot.Process.Available,
		CpuPercent:           snapshot.Host.CpuPercent,
		MemoryTotal:          int64(snapshot.Host.MemoryTotal),
		MemoryUsed:           int64(snapshot.Host.MemoryUsed),
		MemoryPercent:        snapshot.Host.MemoryPercent,
		DiskTotal:            int64(snapshot.Host.DiskTotal),
		DiskUsed:             int64(snapshot.Host.DiskUsed),
		DiskPercent:          snapshot.Host.DiskPercent,
		NetworkReceivedBytes: int64(snapshot.Host.NetworkReceivedBytes),
		NetworkSentBytes:     int64(snapshot.Host.NetworkSentBytes),
		ProcessCpuPercent:    snapshot.Process.CpuPercent,
		ProcessMemoryBytes:   int64(snapshot.Process.MemoryBytes),
		GoroutineNum:         snapshot.Process.Goroutines,
		DatabaseAvailable:    snapshot.Database.Available,
		RedisAvailable:       snapshot.Redis.Available,
		Message:              strings.Trim(message, "；"),
	}).Insert()
	return err
}

func CollectHostSamplesCron(ctx context.Context) error {
	if err := Monitor().CollectHostSamples(ctx); err != nil {
		g.Log().Errorf(ctx, "采集主机监控样本失败 error=%s", safelog.DiagnosticError(err))
		return err
	}
	return nil
}
