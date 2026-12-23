// Package diagnostic 定时采集 Agent 进程和所在机器的运行指标，经 diagnostic 通道上报。
package diagnostic

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"vogo-agent-hostdisk"

	"vogo-agent-client/logging"
	"vogo-agent-client/protocol"
	"vogo-agent-client/remoteconfig"
)

const (
	// DefaultInterval 是远程配置没有给出 diagnosticIntervalSeconds 时的上报间隔。
	DefaultInterval    = 30 * time.Second
	minIntervalSeconds = 5
	maxIntervalSeconds = 3600
	requestTimeout     = 10 * time.Second

	// IntervalSetting 是远程配置里上报间隔的键，Server 给每份 Agent 配置都写了它。
	IntervalSetting = "diagnosticIntervalSeconds"
)

type API interface {
	ReportDiagnostic(context.Context, protocol.DiagnosticReport) error
	TransportStats() protocol.TransportStats
}

// Fill 在进程指标之外补上具体 Agent 自己的数字（在跑的任务、本地缓冲等），返回补全后的报告。
type Fill func(protocol.DiagnosticReport) (protocol.DiagnosticReport, error)

type Reporter struct {
	api     API
	dataDir string
	disks   *hostdisk.Collector
	fill    Fill
	logger  logging.Logger

	interval   atomic.Int64
	mu         sync.Mutex
	sampledAt  time.Time
	sampledCPU time.Duration
}

// NewReporter 返回上报器；dataDir 是要报告剩余空间的数据目录，它所在的磁盘分区一定会上报。
func NewReporter(api API, dataDir string, fill Fill, logger logging.Logger) *Reporter {
	reporter := &Reporter{api: api, dataDir: dataDir, disks: hostdisk.NewCollector(dataDir), fill: fill, logger: logger}
	reporter.SetInterval(DefaultInterval)
	return reporter
}

// ParseInterval 从远程配置读上报间隔，没有写时返回 DefaultInterval。
func ParseInterval(settings map[string]any) (time.Duration, error) {
	value, exists := settings[IntervalSetting]
	if !exists {
		return DefaultInterval, nil
	}
	seconds, valid := remoteconfig.Integer(value)
	if !valid || seconds < minIntervalSeconds || seconds > maxIntervalSeconds {
		return 0, errors.New("remote diagnostic interval must be between 5 and 3600 seconds")
	}
	return time.Duration(seconds) * time.Second, nil
}

func (r *Reporter) SetInterval(interval time.Duration) {
	r.interval.Store(int64(interval))
}

func (r *Reporter) Interval() time.Duration {
	return time.Duration(r.interval.Load())
}

// Run 立即上报一次，之后按间隔上报，直到 ctx 结束。
func (r *Reporter) Run(ctx context.Context) {
	for {
		if err := r.Send(ctx); err != nil {
			r.logger.Warn("Agent diagnostic report failed", "error", err)
		}
		timer := time.NewTimer(r.Interval())
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// Send 采集并上报一次。上报时限从采集完开始算：磁盘读不动时采集要等几秒，不能占掉上报的时间。
func (r *Reporter) Send(ctx context.Context) error {
	report, err := r.Collect(ctx)
	if err != nil {
		return err
	}
	requestCtx, cancel := context.WithTimeout(ctx, min(requestTimeout, r.Interval()))
	defer cancel()
	return r.api.ReportDiagnostic(requestCtx, report)
}

// Collect 采集一份报告。平台或当前时刻取不到的指标留空，并把名字列进 UnavailableMetrics，不填假的零值。
func (r *Reporter) Collect(ctx context.Context) (protocol.DiagnosticReport, error) {
	now := time.Now().UTC()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	diskFree, err := diskFreeBytes(r.dataDir)
	if err != nil {
		r.logger.Warn("read Agent data disk metric failed", "error", err)
		diskFree = nil
	}
	transport := r.api.TransportStats()
	report := protocol.DiagnosticReport{
		CollectedAt: now.Format(time.RFC3339Nano), CpuPercent: r.sampleCPUPercent(now),
		MemoryBytes: processRSSBytes(), HeapBytes: int64(memory.HeapAlloc), DiskFreeBytes: diskFree,
		Goroutines: runtime.NumGoroutine(), GcPauseNs: int64(memory.PauseTotalNs), OpenFds: openFDCount(),
		QueueDepth: transport.QueueDepth, ReconnectCount: transport.ReconnectCount, WebsocketRttMs: transport.WebsocketRTTMs,
		HandlerMetrics: map[string]any{},
	}
	r.collectHost(ctx, &report)
	report.UnavailableMetrics = unavailableMetrics(report)
	return r.fill(report)
}

func unavailableMetrics(report protocol.DiagnosticReport) []string {
	unavailable := make([]string, 0, 8)
	for _, metric := range []struct {
		name      string
		available bool
	}{
		{"cpuPercent", report.CpuPercent != nil}, {"memoryBytes", report.MemoryBytes != nil},
		{"diskFreeBytes", report.DiskFreeBytes != nil}, {"openFds", report.OpenFds != nil},
		{"websocketRttMs", report.WebsocketRttMs != nil}, {"hostCpuPercent", report.HostCpuPercent != nil},
		{"hostMemory", report.HostMemoryTotal != nil}, {"hostDisks", len(report.HostDisks) > 0},
	} {
		if !metric.available {
			unavailable = append(unavailable, metric.name)
		}
	}
	return unavailable
}

// sampleCPUPercent 返回上次采样到现在的 CPU 占用（占全部核的百分比）；第一次采样没有起点，返回 nil。
func (r *Reporter) sampleCPUPercent(now time.Time) *float64 {
	cpuTime, available := processCPUTime()
	if !available {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	previousAt, previousCPU := r.sampledAt, r.sampledCPU
	r.sampledAt, r.sampledCPU = now, cpuTime
	if previousAt.IsZero() || cpuTime < previousCPU || !now.After(previousAt) {
		return nil
	}
	percent := float64(cpuTime-previousCPU) / float64(now.Sub(previousAt)) * 100 / float64(max(1, runtime.NumCPU()))
	percent = min(max(percent, 0), 100)
	return &percent
}
