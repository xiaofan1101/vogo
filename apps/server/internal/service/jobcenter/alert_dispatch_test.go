package jobcenter

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"vogo/internal/security/envelope"
	"vogo/internal/security/safelog"
)

func TestAlertReceiverFingerprintIsStableTenantScopedAndOpaque(t *testing.T) {
	ctx := context.Background()
	fingerprint := func(tenantID string, ruleID int64, channel, receiver string) string {
		t.Helper()
		value, err := AlertReceiverFingerprint(ctx, tenantID, ruleID, channel, receiver)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	first := fingerprint("tenant-a", 17, "email", " Ops@Example.com ")
	canonical := fingerprint("tenant-a", 17, "email", "ops@example.com")
	otherTenant := fingerprint("tenant-b", 17, "email", "ops@example.com")
	otherRule := fingerprint("tenant-a", 18, "email", "ops@example.com")
	webhookCase := fingerprint("tenant-a", 17, "webhook", "https://hooks.example.com/A")
	webhookLower := fingerprint("tenant-a", 17, "webhook", "https://hooks.example.com/a")
	if first != canonical || first == otherTenant || first == otherRule {
		t.Fatalf("unexpected fingerprint scoping: %q %q %q %q", first, canonical, otherTenant, otherRule)
	}
	if webhookCase == webhookLower {
		t.Fatal("only email receivers are case-insensitive")
	}
	decoded, err := hex.DecodeString(first)
	if err != nil || len(decoded) != 32 || strings.Contains(first, "ops") {
		t.Fatalf("fingerprint must be a full opaque SHA-256 value: %q", first)
	}
}

func TestAlertReceiverFingerprintRequiresMasterKey(t *testing.T) {
	envelope.SetLoader(func(context.Context) (envelope.Settings, error) { return envelope.DefaultSettings(), nil })
	t.Cleanup(func() { envelope.SetLoader(nil) })
	if _, err := AlertReceiverFingerprint(context.Background(), "tenant-a", 17, "email", "ops@example.com"); !errors.Is(err, envelope.ErrMasterKeyMissing) {
		t.Fatalf("fingerprint without a master key = %v, want ErrMasterKeyMissing", err)
	}
}

func TestAlertCooldownAndDedupeNeverCompareRandomizedCiphertext(t *testing.T) {
	source := readJobCenterServiceSource(t, "agent.go")
	for _, expected := range []string{
		"receiverFingerprint", "previous.payload->>'receiverFingerprint'=$13",
		"ON CONFLICT (tenant_id,dedupe_key,channel)",
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("alert receiver idempotency missing %q", expected)
		}
	}
	if strings.Contains(source, "previous.receiver=$8") {
		t.Fatal("randomized receiver ciphertext cannot define cooldown equality")
	}
}

type alertResolverFunc func(context.Context, string, string) ([]net.IP, error)

func (f alertResolverFunc) LookupIP(ctx context.Context, network, host string) ([]net.IP, error) {
	return f(ctx, network, host)
}

func TestValidateWebhookEndpointRejectsUnsafeTargets(t *testing.T) {
	publicResolver := alertResolverFunc(func(context.Context, string, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	})
	privateResolver := alertResolverFunc(func(context.Context, string, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("10.0.0.8")}, nil
	})
	mixedResolver := alertResolverFunc(func(context.Context, string, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34"), net.ParseIP("127.0.0.1")}, nil
	})

	for name, testCase := range map[string]struct {
		url      string
		resolver alertIPResolver
	}{
		"http":        {url: "http://example.com/hook", resolver: publicResolver},
		"userinfo":    {url: "https://token@example.com/hook", resolver: publicResolver},
		"fragment":    {url: "https://example.com/hook#secret", resolver: publicResolver},
		"loopback":    {url: "https://127.0.0.1/hook", resolver: publicResolver},
		"private dns": {url: "https://example.com/hook", resolver: privateResolver},
		"mixed dns":   {url: "https://example.com/hook", resolver: mixedResolver},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := validateWebhookEndpoint(context.Background(), testCase.url, testCase.resolver); err == nil {
				t.Fatalf("expected %s to be rejected", testCase.url)
			}
		})
	}

	target, err := validateWebhookEndpoint(context.Background(), "https://example.com:8443/hook", publicResolver)
	if err != nil {
		t.Fatal(err)
	}
	if target.Hostname != "example.com" || target.Port != "8443" || len(target.IPs) != 1 {
		t.Fatalf("unexpected target: %#v", target)
	}
}

func TestIsForbiddenAlertIP(t *testing.T) {
	for _, raw := range []string{
		"0.0.0.0", "127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.1.1", "224.0.0.1", "100.64.0.1", "198.18.0.1", "192.0.0.8",
		"192.0.2.1", "198.51.100.1", "203.0.113.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "fc00::1", "fe80::1", "ff02::1", "64:ff9b::1", "100::1",
		"2001::1", "2001:2::1", "2001:db8::1", "2001:10::1", "2001:20::1",
		"2002::1", "3fff::1", "5f00::1", "fec0::1", "::ffff:100.64.0.1",
	} {
		if !isForbiddenAlertIP(net.ParseIP(raw)) {
			t.Fatalf("expected %s to be forbidden", raw)
		}
	}
	if isForbiddenAlertIP(net.ParseIP("93.184.216.34")) {
		t.Fatal("public IP was rejected")
	}
	if isForbiddenAlertIP(net.ParseIP("2606:4700:4700::1111")) {
		t.Fatal("public IPv6 address was rejected")
	}
}

func TestAlertRetryBackoffIsBounded(t *testing.T) {
	config := alertRuntimeConfig{BaseRetrySeconds: 5, MaxRetrySeconds: 60}
	wants := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, 60 * time.Second, 60 * time.Second}
	for retryCount, want := range wants {
		if got := alertRetryBackoff(retryCount+1, config); got != want {
			t.Fatalf("retry %d backoff = %s, want %s", retryCount+1, got, want)
		}
	}
}

func TestAlertSendingStaleWindowCoversSequentialClaimBatch(t *testing.T) {
	config := alertRuntimeConfig{BatchSize: 20, SendTimeout: 10 * time.Second}
	if got := alertSendingStaleAfter(config); got < 400*time.Second {
		t.Fatalf("stale window %s can reclaim a valid event before a sequential batch finishes", got)
	}
	if got := alertSendingStaleAfter(alertRuntimeConfig{BatchSize: 1, SendTimeout: time.Second}); got != 30*time.Second {
		t.Fatalf("minimum stale window = %s, want 30s", got)
	}
}

func TestAlertDeliveryStateTransitions(t *testing.T) {
	config := alertRuntimeConfig{MaxAttempts: 3, BaseRetrySeconds: 10, MaxRetrySeconds: 60}
	now := time.Date(2026, 8, 13, 1, 2, 3, 0, time.UTC)

	success := nextAlertDeliveryState(2, nil, now, config)
	if success.Status != alertStatusSent || success.RetryCount != 2 || success.SentAt == nil || success.ErrorMessage.Key != "" {
		t.Fatalf("unexpected success state: %#v", success)
	}

	retry := nextAlertDeliveryState(0, errors.New("temporary failure"), now, config)
	if retry.Status != alertStatusFailed || retry.RetryCount != 1 || !retry.ScheduledAt.Equal(now.Add(10*time.Second)) {
		t.Fatalf("unexpected retry state: %#v", retry)
	}

	terminal := nextAlertDeliveryState(2, errors.New("permanent failure"), now, config)
	if terminal.Status != alertStatusFailed || terminal.RetryCount != 3 || !terminal.Terminal {
		t.Fatalf("unexpected terminal state: %#v", terminal)
	}
}

// 投递失败原因写进表时存编码和参数：我们自己的报错存编码，第三方原文作为不翻译的参数，空报错换成通用原因。
func TestAlertDeliveryErrorIsStoredAsCode(t *testing.T) {
	coded := sanitizeAlertDeliveryError(internalError("notification.smtp_auth_failed"))
	if coded.Key != "notification.smtp_auth_failed" {
		t.Fatalf("coded delivery error = %#v", coded)
	}
	raw := sanitizeAlertDeliveryError(errors.New("temporary\nfailure"))
	if raw.Key != safelog.RawTextKey || raw.Params["text"] != "temporary failure" {
		t.Fatalf("raw delivery error = %#v", raw)
	}
	if empty := sanitizeAlertDeliveryError(errors.New(" ")); empty.Key != alertReasonDeliveryFailed {
		t.Fatalf("empty delivery error = %#v", empty)
	}
}

func TestAlertClaimSQLIsAtomicAndHorizontalSafe(t *testing.T) {
	sql := strings.ToUpper(buildClaimAlertEventsSQL())
	for _, expected := range []string{
		"FOR UPDATE SKIP LOCKED",
		"STATUS IN ('QUEUED','FAILED')",
		"SCHEDULED_AT <= NOW()",
		"RETRY_COUNT < $2",
		"SET STATUS='SENDING'",
		"RETURNING",
	} {
		if !strings.Contains(sql, expected) {
			t.Fatalf("alert claim SQL missing %q", expected)
		}
	}
}

func TestStaleSendingRecoveryConsumesRetryBudget(t *testing.T) {
	source := readJobCenterServiceSource(t, "alert_dispatch.go")
	for _, expected := range []string{
		"status='failed',retry_count=retry_count+1",
		"LEAST($4, $5*POWER(2,retry_count))",
		"retry_count<$3",
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("stale sending recovery missing %q", expected)
		}
	}
}

func TestAlertDispatcherRunsOutsideSchedulingLoop(t *testing.T) {
	source := readJobCenterServiceSource(t, "scheduler.go")
	if !strings.Contains(source, "go s.alertDispatchLoop(ctx)") {
		t.Fatal("alert dispatcher must run independently from task scheduling")
	}
	start := strings.Index(source, "func (s *Service) schedulerLoop")
	end := strings.Index(source[start:], "func (s *Service) alertDispatchLoop")
	if start < 0 || end < 0 {
		t.Fatal("scheduler or alert loop missing")
	}
	if strings.Contains(source[start:start+end], "dispatchAlertEvents") {
		t.Fatal("slow alert delivery blocks scheduler loop")
	}
}

func TestNormalizeAlertTargetsValidatesChannelAndReceivers(t *testing.T) {
	channel, receivers, err := normalizeAlertTargets(
		" email ",
		[]string{"ops@example.com", " OPS@example.com ", "ops@example.com"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if channel != "email" || strings.Join(receivers, ",") != "ops@example.com" {
		t.Fatalf("unexpected normalized targets: %#v %#v", channel, receivers)
	}
	for _, testCase := range []struct {
		channel   string
		receivers []string
	}{
		{channel: "", receivers: []string{"ops@example.com"}},
		{channel: "sms", receivers: []string{"ops@example.com"}},
		{channel: "email", receivers: []string{"https://example.com/hook"}},
		{channel: "webhook", receivers: []string{"ops@example.com"}},
		{channel: "email", receivers: []string{"bad\r\nBcc: victim@example.com"}},
	} {
		if _, _, err = normalizeAlertTargets(testCase.channel, testCase.receivers); err == nil {
			t.Fatalf("expected invalid targets %#v %#v", testCase.channel, testCase.receivers)
		}
	}
}

func TestValidateAlertTargetsNetworkResolvesWebhookBeforeSave(t *testing.T) {
	publicResolver := alertResolverFunc(func(context.Context, string, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	})
	privateResolver := alertResolverFunc(func(context.Context, string, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("192.168.1.8")}, nil
	})
	if err := validateAlertTargetsNetwork(context.Background(), "webhook", []string{"https://example.com/hook"}, publicResolver); err != nil {
		t.Fatal(err)
	}
	if err := validateAlertTargetsNetwork(context.Background(), "webhook", []string{"https://example.com/hook"}, privateResolver); err == nil {
		t.Fatal("private webhook DNS result was accepted")
	}
	if err := validateAlertTargetsNetwork(context.Background(), "email", []string{"ops@example.com"}, privateResolver); err != nil {
		t.Fatal("email target unexpectedly used webhook DNS validation")
	}
}

func TestNormalizeAlertEventTypes(t *testing.T) {
	got, err := normalizeAlertEventTypes([]string{" failed ", "timed_out", "failed"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "failed,timed_out" {
		t.Fatalf("unexpected event types: %#v", got)
	}
	for _, values := range [][]string{nil, {"succeeded"}, {"failed", "cancelled"}} {
		if _, err = normalizeAlertEventTypes(values); err == nil {
			t.Fatalf("expected invalid event types %#v", values)
		}
	}
}

func TestSMTPConfigRequiresEncryptedTransport(t *testing.T) {
	for _, config := range []smtpAlertConfig{
		{},
		{Host: "smtp.example.com", Port: 587, From: "alerts@example.com", TLSMode: "plain"},
		{Host: "smtp.example.com", Port: 587, From: "alerts@example.com", Username: "user", Password: "secret"},
	} {
		if err := config.Validate(); err == nil {
			t.Fatalf("expected invalid SMTP config: %#v", config)
		}
	}
	valid := smtpAlertConfig{Host: "smtp.example.com", Port: 587, From: "alerts@example.com", TLSMode: "starttls"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
}

type recordedRoundTrip struct {
	requests []*http.Request
}

func (r *recordedRoundTrip) RoundTrip(request *http.Request) (*http.Response, error) {
	r.requests = append(r.requests, request.Clone(request.Context()))
	if len(r.requests) == 1 {
		return &http.Response{
			StatusCode: http.StatusTemporaryRedirect,
			Header:     http.Header{"Location": []string{"https://127.0.0.1/private"}},
			Body:       io.NopCloser(bytes.NewReader(nil)),
			Request:    request,
		}, nil
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(nil)), Request: request}, nil
}

func TestWebhookRedirectIsRevalidatedByRoundTripper(t *testing.T) {
	transport := &recordedRoundTrip{}
	client := &http.Client{Transport: transport}
	request, err := http.NewRequest(http.MethodPost, "https://example.com/hook", nil)
	if err != nil {
		t.Fatal(err)
	}
	// This unit transport records the redirect target; production's
	// safeWebhookRoundTripper validates every RoundTrip target before dialing.
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if len(transport.requests) != 2 || transport.requests[1].URL.Hostname() != "127.0.0.1" {
		t.Fatalf("redirect was not followed as a separate request: %#v", transport.requests)
	}
	resolver := alertResolverFunc(func(context.Context, string, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	})
	roundTripper := &safeWebhookRoundTripper{resolver: resolver, timeout: time.Second}
	redirectRequest, _ := http.NewRequest(http.MethodPost, transport.requests[1].URL.String(), nil)
	if _, err = roundTripper.RoundTrip(redirectRequest); err == nil {
		t.Fatal("production round tripper accepted loopback redirect")
	}
}

func TestWebhookTransportPinsValidatedIPAndTLSName(t *testing.T) {
	source := readJobCenterServiceSource(t, "alert_security.go")
	for _, expected := range []string{
		"target.IPs", "net.JoinHostPort(ip.String(), target.Port)", "ServerName: target.Hostname",
		"MinVersion: tls.VersionTLS12", "validateWebhookEndpoint(request.Context()",
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("safe webhook transport missing %q", expected)
		}
	}
}
