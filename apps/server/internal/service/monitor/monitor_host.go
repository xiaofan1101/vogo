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
	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
)

type monitorHostSnapshot struct {
	InstanceId string
	SampledAt  time.Time
	Host       model.HostInfo
	Process    model.ProcessInfo
	Database   model.DatabaseInfo
	Redis      model.RedisInfo
	// HostIssues、ProcessIssues 是采集不到的项（编码）：接口按请求语言渲染成 Host.Message、Process.Message，写进样本时存编码。
	HostIssues    i18n.List
	ProcessIssues i18n.List
}

// monitorSampleIssuesKey 是采集说明：参数 issues 是采集不到的项，渲染时按语言用分隔符连接。
const monitorSampleIssuesKey = "monitor.sample_issues"

// monitorIssues 返回采集说明的编码和参数；没有采集不到的项时返回空。
func monitorIssues(issues i18n.List) (string, i18n.Params) {
	if len(issues) == 0 {
		return "", nil
	}
	return monitorSampleIssuesKey, i18n.Params{"issues": issues}
}

// monitorAvailability 判断采集是否完整，并按请求语言渲染采集说明。
func monitorAvailability(ctx context.Context, issues i18n.List) (bool, string) {
	key, params := monitorIssues(issues)
	if key == "" {
		return true, ""
	}
	return false, i18n.T(ctx, key, params)
}

func collectMonitorHostSnapshot(ctx context.Context, includeDependencies bool) monitorHostSnapshot {
	hostname, _ := os.Hostname()
	instanceId := strings.TrimSpace(configSvc.RuntimeStringForTenant(ctx, "default", "monitor.instanceId", hostname))
	if instanceId == "" {
		instanceId = "vogo"
	}
	snapshot := monitorHostSnapshot{InstanceId: instanceId, SampledAt: time.Now().UTC()}
	var hostIssues i18n.List

	if percentages, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(percentages) > 0 {
		snapshot.Host.CpuPercent = percentages[0]
	} else if err != nil {
		hostIssues = append(hostIssues, i18n.M("monitor.cpu_unavailable"))
	}
	if memory, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		snapshot.Host.MemoryTotal = memory.Total
		snapshot.Host.MemoryUsed = memory.Used
		snapshot.Host.MemoryPercent = memory.UsedPercent
	} else {
		hostIssues = append(hostIssues, i18n.M("monitor.memory_unavailable"))
	}
	if usage, err := disk.UsageWithContext(ctx, "."); err == nil {
		snapshot.Host.DiskTotal = usage.Total
		snapshot.Host.DiskUsed = usage.Used
		snapshot.Host.DiskFree = usage.Free
		snapshot.Host.DiskPercent = usage.UsedPercent
	} else {
		hostIssues = append(hostIssues, i18n.M("monitor.disk_unavailable"))
	}
	if counters, err := gnet.IOCountersWithContext(ctx, false); err == nil && len(counters) > 0 {
		snapshot.Host.NetworkReceivedBytes = counters[0].BytesRecv
		snapshot.Host.NetworkSentBytes = counters[0].BytesSent
	} else if err != nil {
		hostIssues = append(hostIssues, i18n.M("monitor.network_unavailable"))
	}
	if uptime, err := host.UptimeWithContext(ctx); err == nil {
		snapshot.Host.Uptime = uptime
	}
	snapshot.HostIssues = hostIssues
	snapshot.Host.Available, snapshot.Host.Message = monitorAvailability(ctx, hostIssues)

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
		var processIssues i18n.List
		if percent, err := current.PercentWithContext(ctx, 0); err == nil {
			snapshot.Process.CpuPercent = percent
		} else {
			processIssues = append(processIssues, i18n.M("monitor.process_cpu_unavailable"))
		}
		if info, err := current.MemoryInfoWithContext(ctx); err == nil {
			snapshot.Process.MemoryBytes = info.RSS
		} else {
			processIssues = append(processIssues, i18n.M("monitor.process_memory_unavailable"))
		}
		snapshot.ProcessIssues = processIssues
	} else {
		snapshot.ProcessIssues = i18n.List{i18n.M("monitor.process_unavailable")}
	}
	snapshot.Process.Available, snapshot.Process.Message = monitorAvailability(ctx, snapshot.ProcessIssues)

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
func (s *MonitorService) CollectHostSamples(ctx context.Context) error {
	// 样本里的说明存编码和参数，趋势接口按查看人的语言渲染。
	snapshot := collectMonitorHostSnapshot(ctx, true)
	message, params := monitorIssues(append(append(i18n.List{}, snapshot.HostIssues...), snapshot.ProcessIssues...))
	_, err := g.DB().Ctx(ctx).Model("public." + dao.MonitorHostSample.Table()).Data(do.MonitorHostSample{
		Id:                   snowflake.GenID(),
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
		Message:              message,
		TextParams:           i18n.ParamsJSON(params),
	}).Insert()
	return err
}

func CollectHostSamplesCron(ctx context.Context) error {
	if err := Default().CollectHostSamples(ctx); err != nil {
		g.Log().Errorf(ctx, "采集主机监控样本失败 error=%s", safelog.DiagnosticError(err))
		return err
	}
	return nil
}

var configSvc = systemconfig.New()
