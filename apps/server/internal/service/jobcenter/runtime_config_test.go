package jobcenter

import (
	"context"
	"testing"
	"time"

	"vogo/internal/library/inputerror"
	systemconfig "vogo/internal/service/system/config"
)

// 后台改了任务中心参数后不用重启：每次用到时读的都是当前值，没保存过的用默认值。
func TestRuntimeConfigFollowsBackendSettingsWithoutRestart(t *testing.T) {
	ctx := context.Background()
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, map[string]string{}))
	service := &Service{configSvc: Default().configSvc}
	if got := service.runtimeConfig(); got.LeaseSeconds != 60 || got.MisfireGrace != 2*time.Second || got.SchedulerBatchSize != 50 {
		t.Fatalf("unset settings must use the defaults: %#v", got)
	}

	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, map[string]string{
		systemconfig.JobMisfireGraceMsKey:          "5000",
		systemconfig.JobSchedulerBatchSizeKey:      "7",
		systemconfig.JobLeaseSecondsKey:            "120",
		systemconfig.JobHeartbeatTimeoutSecondsKey: "90",
		systemconfig.JobLongPollTimeoutSecondsKey:  "0",
		systemconfig.JobMisfireCatchUpLimitKey:     "3",
		systemconfig.JobLogChunkMaxBytesKey:        "2048",
		systemconfig.JobTerminalLogGraceSecondsKey: "30",
		systemconfig.JobCleanupBatchSizeKey:        "250",
		systemconfig.JobAlertBatchSizeKey:          "4",
		systemconfig.JobAlertMaxAttemptsKey:        "2",
		systemconfig.JobAlertBaseRetrySecondsKey:   "30",
		systemconfig.JobAlertMaxRetrySecondsKey:    "45",
		systemconfig.JobAlertTimeoutSecondsKey:     "5",
		systemconfig.JobAlertResponseMaxBytesKey:   "4096",
		systemconfig.JobAlertMaxRedirectsKey:       "1",
	}))
	wantRuntime := runtimeConfig{
		MisfireGrace: 5 * time.Second, SchedulerBatchSize: 7, LeaseSeconds: 120, HeartbeatTimeoutSecond: 90,
		LongPollTimeoutSecond: 0, MisfireCatchUpLimit: 3, LogChunkMaxBytes: 2048, TerminalLogGraceSecond: 30,
	}
	if got := service.runtimeConfig(); got != wantRuntime {
		t.Fatalf("runtime config = %#v, want %#v", got, wantRuntime)
	}
	wantAlert := alertRuntimeConfig{
		BatchSize: 4, MaxAttempts: 2, BaseRetrySeconds: 30, MaxRetrySeconds: 45,
		SendTimeout: 5 * time.Second, ResponseMaxBytes: 4096, MaxRedirects: 1,
	}
	if got := currentAlertRuntimeConfig(); got != wantAlert {
		t.Fatalf("alert config = %#v, want %#v", got, wantAlert)
	}
	if got := cleanupBatchSize(); got != 250 {
		t.Fatalf("cleanup batch size = %d, want 250", got)
	}
	// 告警投递按新的重试参数计算：第二次失败后等 min(30*2, 45) 秒，且已用完 2 次尝试。
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	state := nextAlertDeliveryState(1, context.DeadlineExceeded, now, currentAlertRuntimeConfig())
	if !state.ScheduledAt.Equal(now.Add(45*time.Second)) || !state.Terminal {
		t.Fatalf("alert retry did not follow the new settings: %#v", state)
	}
}

// 扫描间隔改了不用重启：原来 60 秒一轮，等待中改成 100 毫秒后，下一轮不再等满 60 秒。
func TestPeriodicLoopFollowsIntervalChangeWithoutRestart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(context.Background(), map[string]string{systemconfig.JobSchedulerIntervalMsKey: "60000"}))
	runs := make(chan struct{}, 10)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		runPeriodically(ctx, systemconfig.JobSchedulerIntervalMsKey, time.Millisecond, func() { runs <- struct{}{} })
	}()
	waitRun := func(step string, within time.Duration) {
		t.Helper()
		select {
		case <-runs:
		case <-time.After(within):
			t.Fatalf("%s: loop did not run within %s", step, within)
		}
	}
	waitRun("first run", 5*time.Second)
	select {
	case <-runs:
		t.Fatal("loop ran again before the 60s interval elapsed")
	case <-time.After(200 * time.Millisecond):
	}

	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(context.Background(), map[string]string{systemconfig.JobSchedulerIntervalMsKey: "100"}))
	waitRun("after shortening the interval", 5*time.Second)
	waitRun("next round at the new interval", 5*time.Second)

	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("loop did not stop after the context was canceled")
	}
}

// 告警邮件用后台「邮件发送」的配置；没有填 SMTP 服务器时按投递失败处理。
func TestSMTPAlertConfigReadsMailSettings(t *testing.T) {
	ctx := context.Background()
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, map[string]string{}))
	_, err := loadSMTPAlertConfig(ctx)
	if message, ok := inputerror.Message(err); !ok || message.Key != "job.alert_smtp_not_configured" {
		t.Fatalf("missing SMTP server must fail delivery with a reason, got %v", err)
	}

	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, map[string]string{
		systemconfig.MailSMTPHostKey:       "smtp.example.com",
		systemconfig.MailSMTPPortKey:       "465",
		systemconfig.MailSMTPFromKey:       "alerts@example.com",
		systemconfig.MailSMTPTLSModeKey:    systemconfig.MailSMTPTLSImplicit,
		systemconfig.MailSMTPServerNameKey: "mail.example.com",
	}))
	got, err := loadSMTPAlertConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := smtpAlertConfig{Host: "smtp.example.com", Port: 465, From: "alerts@example.com", TLSMode: systemconfig.MailSMTPTLSImplicit, ServerName: "mail.example.com"}
	if got != want {
		t.Fatalf("SMTP config = %#v, want %#v", got, want)
	}
}
