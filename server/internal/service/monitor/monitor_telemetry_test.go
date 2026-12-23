package monitor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"vogo/internal/library/i18n"
	notificationreceiver "vogo/internal/service/notification/receiver"
)

func TestNormalizeTelemetryRouteBoundsCardinalityAndExcludesSensitiveStreams(t *testing.T) {
	tests := []struct {
		path string
		want string
		ok   bool
	}{
		{path: "/api/v1/admin/member/123456789/detail", want: "/admin/member/:id/detail", ok: true},
		{path: "/api/v1/admin/member/01HZXF8Q0P1K1A2B3C4D5E6F7G", want: "/admin/member/:id", ok: true},
		{path: "/api/v1/admin/monitor/info", ok: false},
		{path: "/api/v1/admin/notice/inbox/stream", ok: false},
		{path: "/api/v1/health", ok: false},
		// 所有下载接口和性能诊断页的定时刷新都不计入请求耗时。
		{path: "/api/v1/admin/export-task/download", ok: false},
		{path: "/api/v1/admin/attachment/download", ok: false},
		{path: "/api/v1/admin/platform/backup/download", ok: false},
		{path: "/api/v1/admin/profiling/list", ok: false},
		{path: "/admin/user/list", want: "/admin/user/list", ok: true},
	}
	for _, test := range tests {
		got, ok := normalizeTelemetryRoute(test.path)
		if got != test.want || ok != test.ok {
			t.Fatalf("normalizeTelemetryRoute(%q)=(%q,%v), want (%q,%v)", test.path, got, ok, test.want, test.ok)
		}
	}
}

func TestNormalizeMonitorAlertTargetsRequiresReceiverForEveryChannel(t *testing.T) {
	channels, receivers, err := normalizeMonitorAlertTargets(
		[]string{"EMAIL", "inbox", "email"},
		[]string{"admin@example.com", "12345", "admin@example.com"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(channels, ",") != "email,inbox" || strings.Join(receivers, ",") != "12345,admin@example.com" {
		t.Fatalf("targets=(%v,%v)", channels, receivers)
	}
	if _, _, err = normalizeMonitorAlertTargets([]string{"email", "webhook"}, []string{"admin@example.com"}); err == nil {
		t.Fatal("every selected channel must have a receiver")
	}
	if _, _, err = normalizeMonitorAlertTargets([]string{"webhook"}, []string{"http://example.com/hook"}); err == nil {
		t.Fatal("unsafe webhook receiver must be rejected")
	}
}

func TestMonitorAlertReceiverAndDeliveryErrorsAreMasked(t *testing.T) {
	if got := notificationreceiver.MaskMonitorReceiver("admin@example.com"); got != "***@example.com" {
		t.Fatalf("masked email=%q", got)
	}
	if got := notificationreceiver.MaskMonitorReceiver("https://example.com/hook?token=secret"); got != "https://example.com/***" {
		t.Fatalf("masked webhook=%q", got)
	}
	if got := monitorDeliveryError(errors.New("line one\nsecret")); got.Key != monitorDeliveryFailedKey || len(got.Params) != 0 {
		t.Fatalf("multiline delivery error=%+v", got)
	}
}

func TestTelemetryHistogramPercentileUsesStableUpperBounds(t *testing.T) {
	counts := make([]int64, len(telemetryDurationUpperBounds))
	for _, duration := range []time.Duration{
		5 * time.Millisecond,
		20 * time.Millisecond,
		80 * time.Millisecond,
		120 * time.Millisecond,
		900 * time.Millisecond,
		1100 * time.Millisecond,
		3200 * time.Millisecond,
		6 * time.Second,
	} {
		counts[telemetryHistogramIndex(duration)]++
	}
	if got := telemetryPercentile(counts, 0.50); got != 250 {
		t.Fatalf("p50=%v, want 250", got)
	}
	if got := telemetryPercentile(counts, 0.95); got != 5000 {
		t.Fatalf("p95=%v, want 5000", got)
	}
}

func TestCompareMonitorAlertValueSupportsConfiguredOperators(t *testing.T) {
	tests := []struct {
		value      float64
		threshold  float64
		comparator string
		want       bool
	}{
		{90, 80, ">", true},
		{80, 80, ">=", true},
		{20, 20, "<", false},
		{20, 20, "<=", true},
		{1, 1, "=", true},
		{1, 0, "!=", true},
		{1, 0, "unknown", false},
	}
	for _, test := range tests {
		if got := compareMonitorAlertValue(test.value, test.threshold, test.comparator); got != test.want {
			t.Fatalf("compareMonitorAlertValue(%v,%v,%q)=%v, want %v", test.value, test.threshold, test.comparator, got, test.want)
		}
	}
}

func TestTelemetryQueueOverflowNeverBlocksAndDropsQueryData(t *testing.T) {
	telemetry := &MonitorTelemetryService{queue: make(chan telemetryObservation, 1)}
	telemetry.Observe("tenant-a", "get", "/api/v1/admin/member/123?token=secret", 200, 15*time.Millisecond)
	telemetry.Observe("tenant-a", "get", "/api/v1/admin/member/456?token=other", 500, 20*time.Millisecond)
	if got := telemetry.Dropped(); got != 1 {
		t.Fatalf("dropped=%d, want 1", got)
	}
	observation := <-telemetry.queue
	if observation.Route != "/admin/member/:id" || strings.Contains(observation.Route, "token") {
		t.Fatalf("telemetry route must be normalized without query data: %q", observation.Route)
	}
}

func TestMonitorAlertHitAndNotificationState(t *testing.T) {
	hits, ready := nextMonitorAlertHits(0, 2, true)
	if hits != 1 || ready {
		t.Fatalf("first hit=(%d,%v), want (1,false)", hits, ready)
	}
	hits, ready = nextMonitorAlertHits(hits, 2, true)
	if hits != 2 || !ready {
		t.Fatalf("second hit=(%d,%v), want (2,true)", hits, ready)
	}
	hits, ready = nextMonitorAlertHits(hits, 2, true)
	if hits != 2 || !ready {
		t.Fatalf("firing hit counter must stay capped: (%d,%v)", hits, ready)
	}
	if hits, ready = nextMonitorAlertHits(hits, 2, false); hits != 0 || ready {
		t.Fatalf("healthy sample must reset hit state: (%d,%v)", hits, ready)
	}

	now := time.Date(2026, 8, 30, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-30 * time.Second)
	old := now.Add(-2 * time.Minute)
	if monitorAlertNotificationDue(false, true, nil, 60, now) {
		t.Fatal("silenced rule must not notify")
	}
	if monitorAlertNotificationDue(false, false, &recent, 60, now) {
		t.Fatal("cooldown must suppress repeated notification")
	}
	if !monitorAlertNotificationDue(false, false, &old, 60, now) {
		t.Fatal("elapsed cooldown must permit repeated notification")
	}
	if !monitorAlertNotificationDue(true, false, &recent, 60, now) {
		t.Fatal("new incident must notify immediately")
	}
}

func TestMonitorAvailabilityNeverRepresentsCollectionFailureAsHealthy(t *testing.T) {
	ctx := context.Background()
	if available, message := monitorAvailability(ctx, nil); !available || message != "" {
		t.Fatalf("complete sample=(%v,%q), want healthy", available, message)
	}
	if available, message := monitorAvailability(ctx, i18n.List{i18n.M("monitor.cpu_unavailable")}); available || message != "CPU 信息不可用" {
		t.Fatalf("failed sample=(%v,%q), want explicit unavailable state", available, message)
	}
}

// 未匹配路由的请求统一归入一个桶，非常规请求方法归为 OTHER，路由按字段长度截断；
// 否则攻击者用超长路径或方法名就能让整批遥测写入失败并无限堆积在内存里。
func TestTelemetryObservationBoundsMethodAndRoute(t *testing.T) {
	telemetry := &MonitorTelemetryService{queue: make(chan telemetryObservation, 2)}
	telemetry.Observe("tenant-a", "AAAAAAAAAAAAAAAAAAAA", "", 404, time.Millisecond)
	telemetry.Observe("tenant-a", "get", "/api/v1/"+strings.Repeat("长", 400), 200, time.Millisecond)

	unmatched := <-telemetry.queue
	if unmatched.Method != "OTHER" || unmatched.Route != telemetryUnmatchedRoute {
		t.Fatalf("unmatched request must use bounded labels, got method=%q route=%q", unmatched.Method, unmatched.Route)
	}
	long := <-telemetry.queue
	if long.Method != "GET" || utf8.RuneCountInString(long.Route) > telemetryRouteMaxLength {
		t.Fatalf("route must fit the column, got %d characters", utf8.RuneCountInString(long.Route))
	}
}

// 写入失败的聚合数据只保留有限数量等待重试，超出部分丢弃，内存不会随失败持续增长。
func TestTelemetryRetryKeepsABoundedNumberOfBuckets(t *testing.T) {
	retry := map[telemetryBucketKey]*telemetryBucket{}
	failed := map[telemetryBucketKey]*telemetryBucket{}
	for index := range 5 {
		failed[telemetryBucketKey{TenantID: "t", Route: strings.Repeat("r", index+1)}] = &telemetryBucket{}
	}

	dropped := retainTelemetryRetry(retry, failed, 3)

	if len(retry) != 3 || dropped != 2 {
		t.Fatalf("retry=%d dropped=%d, want 3 and 2", len(retry), dropped)
	}
}

// 任一节点满足条件就算命中，报离阈值最远（最严重）的那个节点；都不满足时不命中。
func TestPickMonitorAlertObservationMatchesAnyNode(t *testing.T) {
	observations := []monitorAlertObservation{{InstanceId: "node-a", Value: 40}, {InstanceId: "node-b", Value: 95}, {InstanceId: "node-c", Value: 97}}
	if picked, matched := pickMonitorAlertObservation(observations, 90, ">"); !matched || picked.InstanceId != "node-c" || picked.Value != 97 {
		t.Fatalf("pick = %+v matched=%v, want node-c at 97", picked, matched)
	}
	if picked, matched := pickMonitorAlertObservation(observations, 50, "<"); !matched || picked.InstanceId != "node-a" {
		t.Fatalf("pick below threshold = %+v matched=%v, want node-a", picked, matched)
	}
	if _, matched := pickMonitorAlertObservation(observations, 98, ">"); matched {
		t.Fatal("no node above the threshold must not match")
	}
	if _, matched := pickMonitorAlertObservation(nil, 0, ">="); matched {
		t.Fatal("no values must not match")
	}
}
