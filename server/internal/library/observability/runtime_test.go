package observability

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
	"vogo/internal/library/i18n"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

// newTestRuntime 返回一个独立的运行时；测试结束时关闭它开启的端点和链路导出。
func newTestRuntime(t *testing.T) *runtime {
	t.Helper()
	r := newRuntime()
	t.Cleanup(func() { r.shutdown(context.Background()) })
	return r
}

func metricsOn(address, token string) Settings {
	settings := DefaultSettings()
	settings.Metrics = MetricsSettings{Enabled: true, Address: address, Token: token}
	return settings
}

// freeAddress 返回一个当前空闲的本机地址。
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

func metricsStatus(t *testing.T, address, token string) int {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, "http://"+address+metricsPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		return 0
	}
	_ = response.Body.Close()
	return response.StatusCode
}

// 改令牌不重新监听：同一个端口上马上按新令牌校验；清空令牌后回到不校验。
func TestApplySwapsTheMetricsTokenWithoutRebinding(t *testing.T) {
	r := newTestRuntime(t)
	address := freeAddress(t)

	if err := r.apply(context.Background(), metricsOn(address, "")); err != nil {
		t.Fatal(err)
	}
	if got := metricsStatus(t, address, ""); got != http.StatusOK {
		t.Fatalf("没有令牌时 GET /metrics = %d, want 200", got)
	}
	if err := r.apply(context.Background(), metricsOn(address, validMetricsToken)); err != nil {
		t.Fatal(err)
	}
	if got := metricsStatus(t, address, ""); got != http.StatusUnauthorized {
		t.Fatalf("设置令牌后不带令牌 GET /metrics = %d, want 401", got)
	}
	if got := metricsStatus(t, address, validMetricsToken); got != http.StatusOK {
		t.Fatalf("带正确令牌 GET /metrics = %d, want 200", got)
	}
	status := r.status()
	if !status.Metrics.Running || status.Metrics.Address != address || !status.Metrics.TokenRequired || status.Metrics.Error.Key != "" {
		t.Fatalf("status = %+v", status.Metrics)
	}
}

// 改监听地址时先在新地址开好再关旧的；新地址被占用时保留原来的端点，状态里写明原因。
func TestApplyMovesTheEndpointAndKeepsTheOldOneWhenTheNewAddressIsTaken(t *testing.T) {
	r := newTestRuntime(t)
	first := freeAddress(t)
	if err := r.apply(context.Background(), metricsOn(first, "")); err != nil {
		t.Fatal(err)
	}

	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = occupied.Close() })
	err = r.apply(context.Background(), metricsOn(occupied.Addr().String(), ""))
	if err == nil || !strings.Contains(err.Error(), "监听") {
		t.Fatalf("apply() = %v, want a listen error", err)
	}
	if got := metricsStatus(t, first, ""); got != http.StatusOK {
		t.Fatalf("新地址失败后原端点 GET /metrics = %d, want 200", got)
	}
	// 状态里的原因是待翻译的编码，带着失败的地址；英文界面看到的是英文。
	status := r.status()
	english := i18n.Text(i18n.EnUS, status.Metrics.Error.Key, status.Metrics.Error.Params)
	if status.Metrics.Address != first || status.Metrics.Error.Key != "observability.metrics_listen_failed" ||
		!strings.Contains(english, occupied.Addr().String()) || regexp.MustCompile(`\p{Han}`).MatchString(english) {
		t.Fatalf("status = %+v, want the old address and the raw listen error", status.Metrics)
	}

	second := freeAddress(t)
	if err := r.apply(context.Background(), metricsOn(second, "")); err != nil {
		t.Fatal(err)
	}
	if got := metricsStatus(t, second, ""); got != http.StatusOK {
		t.Fatalf("新地址 GET /metrics = %d, want 200", got)
	}
	if got := metricsStatus(t, first, ""); got != 0 {
		t.Fatalf("换地址后旧地址仍有响应 %d", got)
	}
	if status := r.status(); status.Metrics.Address != second || status.Metrics.Error.Key != "" {
		t.Fatalf("status = %+v", status.Metrics)
	}
}

func TestApplyClosesTheEndpointWhenMetricsAreDisabled(t *testing.T) {
	r := newTestRuntime(t)
	address := freeAddress(t)
	if err := r.apply(context.Background(), metricsOn(address, "")); err != nil {
		t.Fatal(err)
	}

	disabled := DefaultSettings()
	disabled.Metrics.Enabled = false
	if err := r.apply(context.Background(), disabled); err != nil {
		t.Fatal(err)
	}

	if got := metricsStatus(t, address, ""); got != 0 {
		t.Fatalf("关闭后 GET /metrics = %d, want connection refused", got)
	}
	if status := r.status(); status.Metrics.Running || status.Metrics.Address != "" {
		t.Fatalf("status = %+v", status.Metrics)
	}
}

func TestApplyRejectsInvalidSettingsAndKeepsTheCurrentOnes(t *testing.T) {
	r := newTestRuntime(t)
	address := freeAddress(t)
	if err := r.apply(context.Background(), metricsOn(address, "")); err != nil {
		t.Fatal(err)
	}

	if err := r.apply(context.Background(), metricsOn("10.0.0.8:9464", "")); err == nil {
		t.Fatal("非回环地址没有令牌必须被拒绝")
	}
	if got := metricsStatus(t, address, ""); got != http.StatusOK {
		t.Fatalf("无效设置不能影响当前端点，GET /metrics = %d", got)
	}
}

// useSwitchTracer 让测试期间的全局 TracerProvider 指向 r，结束时恢复。
func useSwitchTracer(t *testing.T, r *runtime) {
	t.Helper()
	previousProvider, previousPropagator, previousHandler := otel.GetTracerProvider(), otel.GetTextMapPropagator(), otel.GetErrorHandler()
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
		otel.SetErrorHandler(previousHandler)
	})
	r.installGlobals(context.Background())
}

func tracingOn(endpoint string, percent int) Settings {
	settings := DefaultSettings()
	settings.Metrics.Enabled = false
	settings.Tracing = TracingSettings{Enabled: true, Endpoint: endpoint, SamplePercent: percent, ServiceName: "vogo-test"}
	return settings
}

func requestSpan(tracer trace.Tracer, name string) {
	_, span := tracer.Start(context.Background(), name, trace.WithSpanKind(trace.SpanKindServer))
	span.End()
}

// 链路追踪可以在运行中开关：开启前拿到的 tracer 在开启后也会发出 span；关闭时发完剩余 span，之后的 span 不再发出。
func TestApplyTurnsTracingOnAndOffAtRuntime(t *testing.T) {
	receiver := &otlpReceiver{}
	collector := httptest.NewServer(receiver)
	t.Cleanup(collector.Close)
	r := newTestRuntime(t)
	useSwitchTracer(t, r)
	early := otel.Tracer("early")

	if err := r.apply(context.Background(), tracingOn(collector.URL+"/v1/traces", 100)); err != nil {
		t.Fatal(err)
	}
	requestSpan(early, "span-while-enabled")
	off := tracingOn(collector.URL+"/v1/traces", 100)
	off.Tracing.Enabled = false
	if err := r.apply(context.Background(), off); err != nil {
		t.Fatal(err)
	}
	requestSpan(early, "span-after-disabled")
	r.shutdown(context.Background())

	body := receiver.received()
	if !bytes.Contains(body, []byte("span-while-enabled")) || !bytes.Contains(body, []byte("vogo-test")) {
		t.Fatalf("开启期间的 span 没有发出（%d 字节）", len(body))
	}
	if bytes.Contains(body, []byte("span-after-disabled")) {
		t.Fatal("关闭后的 span 不应发出")
	}
	if status := r.status(); status.Tracing.Running {
		t.Fatalf("status = %+v", status.Tracing)
	}
}

// 只改采样百分比不重建导出：同一个 provider 立即按新比例采样。
func TestApplyChangesTheSamplePercentInPlace(t *testing.T) {
	collector := httptest.NewServer(&otlpReceiver{})
	t.Cleanup(collector.Close)
	r := newTestRuntime(t)
	useSwitchTracer(t, r)
	tracer := otel.Tracer("ratio")

	if err := r.apply(context.Background(), tracingOn(collector.URL+"/v1/traces", 100)); err != nil {
		t.Fatal(err)
	}
	provider := r.tracing.provider
	_, sampled := tracer.Start(context.Background(), "all", trace.WithSpanKind(trace.SpanKindServer))
	sampled.End()
	if err := r.apply(context.Background(), tracingOn(collector.URL+"/v1/traces", 0)); err != nil {
		t.Fatal(err)
	}
	_, dropped := tracer.Start(context.Background(), "none", trace.WithSpanKind(trace.SpanKindServer))
	dropped.End()

	if r.tracing.provider != provider {
		t.Fatal("只改采样百分比不应重建 provider")
	}
	if !sampled.SpanContext().IsSampled() || dropped.SpanContext().IsSampled() {
		t.Fatalf("100%% 时 sampled=%t，0%% 时 sampled=%t", sampled.SpanContext().IsSampled(), dropped.SpanContext().IsSampled())
	}
	if status := r.status(); !status.Tracing.Running || status.Tracing.SamplePercent != 0 || status.Tracing.Collector != collector.URL {
		t.Fatalf("status = %+v", status.Tracing)
	}
}

// 读取后台设置失败时，从没应用过设置的进程用默认值；已经在用后台设置的进程保持不变。
func TestApplyDefaultsOnlyWhenNothingWasApplied(t *testing.T) {
	r := newTestRuntime(t)
	address := freeAddress(t)

	if r.applied() {
		t.Fatal("新运行时不应标记为已应用")
	}
	if err := r.apply(context.Background(), metricsOn(address, "")); err != nil {
		t.Fatal(err)
	}
	if err := r.applyDefaultsIfUnset(context.Background()); err != nil {
		t.Fatal(err)
	}
	if status := r.status(); status.Metrics.Address != address {
		t.Fatalf("已应用后台设置时不能换成默认值，status = %+v", status.Metrics)
	}
}
