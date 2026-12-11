package jobcenter

import (
	"context"
	"time"

	systemconfig "vogo/internal/service/system/config"
)

// 任务中心的运行参数在后台「系统配置」的任务中心一组（只有平台能改），不填用默认值，取值范围和几项之间的关系在保存时校验。
// 这里每次用到时读当前值（进程内快照），后台改了不用重启；调度、告警投递和清理的循环每轮按最新的间隔等待（见 runPeriodically）。

// runtimeConfig 是调度和 Agent 接口用的运行参数。
type runtimeConfig struct {
	MisfireGrace           time.Duration
	SchedulerBatchSize     int
	LeaseSeconds           int
	HeartbeatTimeoutSecond int
	LongPollTimeoutSecond  int
	MisfireCatchUpLimit    int
	LogChunkMaxBytes       int
	TerminalLogGraceSecond int
}

func (s *Service) runtimeConfig() runtimeConfig {
	value := systemconfig.Config().PlatformRuntimeInt
	return runtimeConfig{
		MisfireGrace:           time.Duration(value(systemconfig.JobMisfireGraceMsKey)) * time.Millisecond,
		SchedulerBatchSize:     value(systemconfig.JobSchedulerBatchSizeKey),
		LeaseSeconds:           value(systemconfig.JobLeaseSecondsKey),
		HeartbeatTimeoutSecond: value(systemconfig.JobHeartbeatTimeoutSecondsKey),
		LongPollTimeoutSecond:  value(systemconfig.JobLongPollTimeoutSecondsKey),
		MisfireCatchUpLimit:    value(systemconfig.JobMisfireCatchUpLimitKey),
		LogChunkMaxBytes:       value(systemconfig.JobLogChunkMaxBytesKey),
		TerminalLogGraceSecond: value(systemconfig.JobTerminalLogGraceSecondsKey),
	}
}

// alertRuntimeConfig 是告警投递的运行参数。
type alertRuntimeConfig struct {
	BatchSize        int
	MaxAttempts      int
	BaseRetrySeconds int
	MaxRetrySeconds  int
	SendTimeout      time.Duration
	ResponseMaxBytes int64
	MaxRedirects     int
}

func currentAlertRuntimeConfig() alertRuntimeConfig {
	value := systemconfig.Config().PlatformRuntimeInt
	return alertRuntimeConfig{
		BatchSize:        value(systemconfig.JobAlertBatchSizeKey),
		MaxAttempts:      value(systemconfig.JobAlertMaxAttemptsKey),
		BaseRetrySeconds: value(systemconfig.JobAlertBaseRetrySecondsKey),
		MaxRetrySeconds:  value(systemconfig.JobAlertMaxRetrySecondsKey),
		SendTimeout:      time.Duration(value(systemconfig.JobAlertTimeoutSecondsKey)) * time.Second,
		ResponseMaxBytes: int64(value(systemconfig.JobAlertResponseMaxBytesKey)),
		MaxRedirects:     value(systemconfig.JobAlertMaxRedirectsKey),
	}
}

// cleanupBatchSize 是历史数据清理每批删除的行数；保留天数在系统参数里按租户维护（见 jobRetentionForTenantTx）。
func cleanupBatchSize() int {
	return systemconfig.Config().PlatformRuntimeInt(systemconfig.JobCleanupBatchSizeKey)
}

// runPeriodically 先执行一次 run，之后每隔一个间隔再执行，直到 ctx 取消。间隔是后台配置项 intervalKey 的当前值乘以 unit，
// 下一轮从上一轮开始时算起（run 超过间隔时紧接着执行）。等待中间隔被改了，按新间隔重新计算下一轮的时间，不用等旧间隔到期。
func runPeriodically(ctx context.Context, intervalKey string, unit time.Duration, run func()) {
	// 登记时会先通知一次，之后值变化时再通知；多出来的通知只让等待按当前值重算一遍。
	changed := make(chan struct{}, 1)
	stop := systemconfig.Config().OnPlatformRuntimeChange(ctx, []string{intervalKey}, func(context.Context) {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	defer stop()
	for {
		startedAt := time.Now()
		run()
		if !waitNextRound(ctx, startedAt, intervalKey, unit, changed) {
			return
		}
	}
}

// waitNextRound 等到 startedAt 之后一个间隔；收到 changed 时按当前间隔重新计算。ctx 取消时返回 false。
func waitNextRound(ctx context.Context, startedAt time.Time, intervalKey string, unit time.Duration, changed <-chan struct{}) bool {
	for {
		interval := time.Duration(systemconfig.Config().PlatformRuntimeInt(intervalKey)) * unit
		timer := time.NewTimer(time.Until(startedAt.Add(interval)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
			return true
		case <-changed:
			timer.Stop()
		}
	}
}
