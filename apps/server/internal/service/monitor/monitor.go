package monitor

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/buildinfo"
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	sessionservice "vogo/internal/service/system/session"
)

type MonitorService struct {
	configSvc           *systemconfig.Service
	monitorTelemetrySvc *MonitorTelemetryService
	onlineSvc           *sessionservice.Service

	startTime time.Time
	// samplingOnce 保证每个进程只启动一个主机采样循环。
	samplingOnce sync.Once
	cpuMu        sync.Mutex
	lastCPUTime  time.Duration
	lastCPUWall  time.Time
}

var monitorService = &MonitorService{
	configSvc:           systemconfig.New(),
	monitorTelemetrySvc: DefaultTelemetry(),
	onlineSvc:           sessionservice.New(),
	startTime:           time.Now()}

func Default() *MonitorService { return monitorService }

func (s *MonitorService) GetServerInfo(ctx context.Context) (*model.ServerInfoOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	threshold := s.configSvc.RuntimeInt(ctx, "monitor.slowRequestThresholdMs", 1000)
	if threshold < 1 {
		threshold = 1000
	}
	var (
		slowRequests    model.SlowRequestInfo
		databaseHealthy bool
	)
	if err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		slowRequests, databaseHealthy = buildSlowRequestInfoTx(ctx, tx, tenantId, threshold)
		return nil
	}); err != nil {
		return nil, err
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	hostname, _ := os.Hostname()
	snapshot := collectMonitorHostSnapshot(ctx, false)
	databaseInfo := buildDatabaseInfo(ctx, databaseHealthy)
	redisInfo := buildRedisInfo(ctx)

	return &model.ServerInfoOutput{
		Os: model.OsInfo{
			Hostname: hostname,
			Os:       runtime.GOOS,
			Arch:     runtime.GOARCH,
		},
		Runtime: model.RuntimeInfo{
			Version:      buildinfo.Version,
			Commit:       buildinfo.Commit,
			BuildTime:    buildinfo.BuildTime,
			GoVersion:    runtime.Version(),
			GoroutineNum: runtime.NumGoroutine(),
			CpuNum:       runtime.NumCPU(),
			Uptime:       int64(time.Since(s.startTime).Seconds()),
		},
		Memory:       buildMemoryInfo(mem),
		Cpu:          s.buildCPUInfo(),
		Disk:         buildDiskInfo(ctx),
		Network:      buildNetworkInfo(ctx),
		Host:         snapshot.Host,
		Process:      snapshot.Process,
		Database:     mergeDatabaseHealth(ctx, databaseInfo, databaseHealthy),
		Redis:        redisInfo,
		SlowRequests: slowRequests,
	}, nil
}

func mergeDatabaseHealth(ctx context.Context, info model.DatabaseInfo, monitoringQueryHealthy bool) model.DatabaseInfo {
	if !monitoringQueryHealthy {
		info.Available = false
		info.Message = i18n.T(ctx, "monitor.database_query_failed", nil)
	}
	return info
}

func buildMemoryInfo(mem runtime.MemStats) model.MemoryInfo {
	return model.MemoryInfo{
		Alloc:      mem.Alloc,
		TotalAlloc: mem.TotalAlloc,
		Sys:        mem.Sys,
		NumGC:      mem.NumGC,
	}
}

func (s *MonitorService) buildCPUInfo() model.CpuInfo {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return model.CpuInfo{}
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

	return model.CpuInfo{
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

func buildDiskInfo(ctx context.Context) model.DiskInfo {
	var stats syscall.Statfs_t
	if err := syscall.Statfs(".", &stats); err != nil {
		return model.DiskInfo{Message: i18n.T(ctx, "monitor.disk_unavailable", nil)}
	}
	blockSize := uint64(stats.Bsize)
	total := stats.Blocks * blockSize
	free := stats.Bavail * blockSize
	used := (stats.Blocks - stats.Bfree) * blockSize
	return model.DiskInfo{Available: true, Total: total, Used: used, Free: free}
}

func buildNetworkInfo(ctx context.Context) model.NetworkInfo {
	if runtime.GOOS != "linux" {
		return model.NetworkInfo{Message: i18n.T(ctx, "monitor.network_stats_unsupported", nil)}
	}
	content, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return model.NetworkInfo{Message: i18n.T(ctx, "monitor.network_unavailable", nil)}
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
	return model.NetworkInfo{Available: true, ReceivedBytes: received, SentBytes: sent}
}

func buildDatabaseInfo(ctx context.Context, healthy bool) model.DatabaseInfo {
	info := model.DatabaseInfo{Available: healthy}
	if !healthy {
		info.Message = i18n.T(ctx, "monitor.database_query_failed", nil)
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

func buildRedisInfo(ctx context.Context) model.RedisInfo {
	startedAt := time.Now()
	value, err := g.Redis().Do(ctx, "PING")
	latency := time.Since(startedAt).Milliseconds()
	if err != nil || !strings.EqualFold(value.String(), "PONG") {
		return model.RedisInfo{LatencyMs: latency, Message: i18n.T(ctx, "monitor.redis_unavailable", nil)}
	}
	return model.RedisInfo{Available: true, LatencyMs: latency}
}

// buildSlowRequestInfoTx 统计慢请求并列出最近 5 条。数据来自操作日志，与操作日志列表使用同一个数据范围：
// 只能看本人或本部门数据的角色，看不到范围外用户的用户名和访问路径。
func buildSlowRequestInfoTx(ctx context.Context, tx gdb.TX, tenantId string, threshold int) (model.SlowRequestInfo, bool) {
	info := model.SlowRequestInfo{ThresholdMs: threshold, Items: []model.SlowRequestItem{}}
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		info.Message = i18n.T(ctx, "monitor.slow_request_stats_unavailable", nil)
		return info, false
	}
	query := func() *gdb.Model {
		return systemaccess.ApplyDataScopeModelCondition(
			dao.SysLog.Ctx(ctx).TX(tx).As("l").Where("l.tenant_id", tenantId).Where("l.duration >= ?", threshold),
			systemaccess.DataScopeColumns{Alias: "l", UserIdColumn: "user_id"}, dataScope)
	}
	count, err := query().Count()
	if err != nil {
		info.Message = i18n.T(ctx, "monitor.slow_request_stats_unavailable", nil)
		return info, false
	}
	if err := query().Fields("l.method, l.url, l.status, l.duration, l.username, l.created_at").
		Order("l.created_at DESC").
		Limit(5).
		Scan(&info.Items); err != nil {
		info.Message = i18n.T(ctx, "monitor.slow_request_details_unavailable", nil)
		return info, false
	}
	info.Available = true
	info.Count = count
	return info, true
}
