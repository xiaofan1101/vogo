package monitor

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"

	"vogo-agent-hostdisk"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

const (
	// monitorHostSampleInterval 是每台 Server 采集自己主机样本的间隔。
	monitorHostSampleInterval = time.Minute
	// monitorHostSampleTimeout 是一次采集（含数据库、Redis 探测和写入）最长的用时，超时放弃这一次，下一个间隔照常再采。
	monitorHostSampleTimeout = 30 * time.Second
	// monitorDefaultInstanceId 是取不到主机名时样本记的节点标识。
	monitorDefaultInstanceId = "vogo"
	// monitorInstanceIdMaxLength 是样本表 instance_id 列的长度上限。
	monitorInstanceIdMaxLength = 128
)

// monitorHostDisks 采集本机的磁盘分区；工作目录所在的分区一定会列出来。
var monitorHostDisks = hostdisk.NewCollector(".")

type monitorHostSnapshot struct {
	SampledAt time.Time
	Host      model.HostInfo
	Process   model.ProcessInfo
	Database  model.DatabaseInfo
	Redis     model.RedisInfo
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

// monitorInstanceId 是本机样本的节点标识：主机名（容器里是容器或 Pod 的主机名）。不读后台配置：后台配置所有节点共用，
// 配了会把各节点的样本记成同一个节点。
func monitorInstanceId() string {
	hostname, _ := os.Hostname()
	return monitorInstanceIdOf(hostname)
}

// monitorInstanceIdOf 是主机名在样本里的节点标识，写样本和按节点查样本都用它。
func monitorInstanceIdOf(hostname string) string {
	hostname = strings.TrimSpace(hostname)
	if hostname == "" {
		return monitorDefaultInstanceId
	}
	if len(hostname) > monitorInstanceIdMaxLength {
		return hostname[:monitorInstanceIdMaxLength]
	}
	return hostname
}

func collectMonitorHostSnapshot(ctx context.Context, includeDependencies bool) monitorHostSnapshot {
	snapshot := monitorHostSnapshot{SampledAt: time.Now().UTC()}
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

// StartHostSampling 启动本进程的主机采样：每台 Server 各自采集自己的样本，启动时先采一次，之后每分钟一次，
// ctx 结束（进程退出）时停止。
func (s *MonitorService) StartHostSampling(ctx context.Context) {
	s.samplingOnce.Do(func() {
		go s.runHostSampling(ctx, monitorInstanceId(), monitorHostSampleInterval)
	})
}

func (s *MonitorService) runHostSampling(ctx context.Context, instanceId string, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		s.collectHostSampleOnce(ctx, instanceId)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// collectHostSampleOnce 采一次样本并写入；失败只记日志，下一个间隔照常再采。进程退出打断的这一次不记。
func (s *MonitorService) collectHostSampleOnce(ctx context.Context, instanceId string) {
	sampleCtx, cancel := context.WithTimeout(gctx.WithSpan(ctx, "monitor.collectHostSample"), monitorHostSampleTimeout)
	defer cancel()
	if err := s.collectHostSample(sampleCtx, instanceId); err != nil && ctx.Err() == nil {
		g.Log().Errorf(sampleCtx, "采集主机监控样本失败 instance=%s error=%s", instanceId, safelog.DiagnosticError(err))
	}
	if err := reportHostDisks(sampleCtx); err != nil && ctx.Err() == nil {
		g.Log().Warningf(sampleCtx, "采集本机磁盘分区失败 instance=%s error=%s", instanceId, safelog.DiagnosticError(err))
	}
}

// reportHostDisks 采集本机的磁盘分区，写进本进程的 Server 节点记录。放在样本之后：磁盘读不动时要等几秒，不能耽误样本。
func reportHostDisks(ctx context.Context) error {
	disks, err := monitorHostDisks.Collect(ctx)
	if err != nil {
		return err
	}
	return servernode.ReportHostDisks(ctx, disks)
}

// collectHostSample 采集本机的一条样本，记在节点 instanceId 名下，写进全局表 public.monitor_host_sample。
func (s *MonitorService) collectHostSample(ctx context.Context, instanceId string) error {
	// 样本里的说明存编码和参数，趋势接口按查看人的语言渲染。
	snapshot := collectMonitorHostSnapshot(ctx, true)
	message, params := monitorIssues(append(append(i18n.List{}, snapshot.HostIssues...), snapshot.ProcessIssues...))
	sample := do.MonitorHostSample{
		Id:                   snowflake.GenID(),
		InstanceId:           instanceId,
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
	}
	// 同一台机器上可能有几个进程，记上节点号才分得开；没领节点号的进程（测试）不记。
	if identity, ok := servernode.Current(); ok {
		sample.NodeId = identity.NodeID
	}
	_, err := g.DB().Ctx(ctx).Model("public." + dao.MonitorHostSample.Table()).Data(sample).Insert()
	return err
}
