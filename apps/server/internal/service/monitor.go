package service

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/dao"
	"vogo/internal/model/do"
)

type sMonitor struct {
	startTime   time.Time
	cpuMu       sync.Mutex
	lastCPUTime time.Duration
	lastCPUWall time.Time
}

var monitorService = &sMonitor{startTime: time.Now()}

func Monitor() *sMonitor { return monitorService }

func (s *sMonitor) GetServerInfo(ctx context.Context) (*v1.ServerInfoRes, error) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	hostname, _ := os.Hostname()
	slowRequests, databaseHealthy := buildSlowRequestInfo(ctx)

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
		Memory:       buildMemoryInfo(mem),
		Cpu:          s.buildCPUInfo(),
		Disk:         buildDiskInfo(),
		Network:      buildNetworkInfo(),
		Database:     buildDatabaseInfo(ctx, databaseHealthy),
		Redis:        buildRedisInfo(ctx),
		SlowRequests: slowRequests,
	}, nil
}

func buildMemoryInfo(mem runtime.MemStats) v1.MemoryInfo {
	return v1.MemoryInfo{
		Alloc:      mem.Alloc,
		TotalAlloc: mem.TotalAlloc,
		Sys:        mem.Sys,
		NumGC:      mem.NumGC,
	}
}

func (s *sMonitor) buildCPUInfo() v1.CpuInfo {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return v1.CpuInfo{}
	}
	userTime := time.Duration(usage.Utime.Sec)*time.Second + time.Duration(usage.Utime.Usec)*time.Microsecond
	systemTime := time.Duration(usage.Stime.Sec)*time.Second + time.Duration(usage.Stime.Usec)*time.Microsecond
	cpuTime := userTime + systemTime
	now := time.Now()

	s.cpuMu.Lock()
	deltaCPU := cpuTime - s.lastCPUTime
	deltaWall := now.Sub(s.lastCPUWall)
	if s.lastCPUWall.IsZero() {
		deltaWall = 0
	}
	s.lastCPUTime = cpuTime
	s.lastCPUWall = now
	s.cpuMu.Unlock()

	return v1.CpuInfo{
		Available:     true,
		UsagePercent:  calculateCPUUsagePercent(deltaCPU, deltaWall, runtime.NumCPU()),
		UserSeconds:   userTime.Seconds(),
		SystemSeconds: systemTime.Seconds(),
	}
}

func calculateCPUUsagePercent(cpuTime, wallTime time.Duration, cpuCount int) float64 {
	if cpuTime < 0 || wallTime <= 0 {
		return 0
	}
	usage := float64(cpuTime) / float64(wallTime) * 100
	maxUsage := float64(cpuCount) * 100
	if cpuCount > 0 && usage > maxUsage {
		return maxUsage
	}
	return usage
}

func buildDiskInfo() v1.DiskInfo {
	var stats syscall.Statfs_t
	if err := syscall.Statfs(".", &stats); err != nil {
		return v1.DiskInfo{Message: "磁盘信息不可用"}
	}
	blockSize := uint64(stats.Bsize)
	total := stats.Blocks * blockSize
	free := stats.Bavail * blockSize
	used := (stats.Blocks - stats.Bfree) * blockSize
	return v1.DiskInfo{Available: true, Total: total, Used: used, Free: free}
}

func buildNetworkInfo() v1.NetworkInfo {
	if runtime.GOOS != "linux" {
		return v1.NetworkInfo{Message: "当前操作系统不提供标准网络统计"}
	}
	content, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return v1.NetworkInfo{Message: "网络信息不可用"}
	}
	var received, sent uint64
	for _, line := range strings.Split(string(content), "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 9 {
			continue
		}
		rx, rxErr := strconv.ParseUint(fields[0], 10, 64)
		tx, txErr := strconv.ParseUint(fields[8], 10, 64)
		if rxErr == nil {
			received += rx
		}
		if txErr == nil {
			sent += tx
		}
	}
	return v1.NetworkInfo{Available: true, ReceivedBytes: received, SentBytes: sent}
}

func buildDatabaseInfo(ctx context.Context, healthy bool) v1.DatabaseInfo {
	info := v1.DatabaseInfo{Available: healthy}
	if !healthy {
		info.Message = "数据库监控查询失败"
	}
	for _, item := range g.DB().Stats(ctx) {
		stats := item.Stats()
		info.OpenConnections += stats.OpenConnections
		info.InUse += stats.InUse
		info.Idle += stats.Idle
		info.WaitCount += stats.WaitCount
		info.WaitDurationMs += stats.WaitDuration.Milliseconds()
		info.MaxOpen += stats.MaxOpenConnections
	}
	return info
}

func buildRedisInfo(ctx context.Context) v1.RedisInfo {
	startedAt := time.Now()
	value, err := g.Redis().Do(ctx, "PING")
	latency := time.Since(startedAt).Milliseconds()
	if err != nil || !strings.EqualFold(value.String(), "PONG") {
		return v1.RedisInfo{LatencyMs: latency, Message: "Redis 连接失败"}
	}
	return v1.RedisInfo{Available: true, LatencyMs: latency}
}

func buildSlowRequestInfo(ctx context.Context) (v1.SlowRequestInfo, bool) {
	threshold := Config().RuntimeInt(ctx, "monitor.slowRequestThresholdMs", "", 1000)
	if threshold < 1 {
		threshold = 1000
	}
	info := v1.SlowRequestInfo{ThresholdMs: threshold, Items: []v1.SlowRequestItem{}}
	query := dao.SysLog.Ctx(ctx).
		Where(do.SysLog{TenantId: tenantIdFromContext(ctx)}).
		Where("duration >= ?", threshold)
	count, err := query.Count()
	if err != nil {
		info.Message = "慢请求统计不可用"
		return info, false
	}
	if err := dao.SysLog.Ctx(ctx).
		Where(do.SysLog{TenantId: tenantIdFromContext(ctx)}).
		Where("duration >= ?", threshold).
		Fields("method, url, status, duration, username, created_at").
		Order("created_at DESC").
		Limit(5).
		Scan(&info.Items); err != nil {
		info.Message = "慢请求明细不可用"
		return info, false
	}
	info.Available = true
	info.Count = count
	return info, true
}
