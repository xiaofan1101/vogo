package monitor

import (
	"errors"
	"strings"
	"testing"
	"time"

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
	if got := sanitizeMonitorDeliveryError(errors.New("line one\nsecret")); got != "告警发送失败" {
		t.Fatalf("multiline delivery error=%q", got)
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
	telemetry := &sMonitorTelemetry{queue: make(chan telemetryObservation, 1)}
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
	if available, message := monitorAvailability(nil); !available || message != "" {
		t.Fatalf("complete sample=(%v,%q), want healthy", available, message)
	}
	if available, message := monitorAvailability([]string{"", "CPU 信息不可用"}); available || message != "CPU 信息不可用" {
		t.Fatalf("failed sample=(%v,%q), want explicit unavailable state", available, message)
	}
}
