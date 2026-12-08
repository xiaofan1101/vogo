package observability

import (
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"vogo/internal/library/buildinfo"
	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
)

// Status 是本进程指标端点和链路追踪的实际状态，供后台显示。
type Status struct {
	Metrics MetricsStatus
	Tracing TracingStatus
}

// MetricsStatus 是指标端点的实际状态。
type MetricsStatus struct {
	Running bool
	// Address 是实际监听的地址，没有运行时为空。
	Address       string
	TokenRequired bool
	// Error 是最近一次按设置开启或换地址失败的原因（待按请求语言翻译，编码为空表示没有失败）；失败时保留原来的端点。
	Error i18n.Message
}

// TracingStatus 是链路追踪的实际状态。
type TracingStatus struct {
	Running bool
	// Collector 是上报地址的协议和主机，不含路径。
	Collector     string
	SamplePercent int
	// Error 是最近一次按设置开启失败的原因（待按请求语言翻译，编码为空表示没有失败）。
	Error i18n.Message
	// LastExportError 是开启后最近一次发送失败的原因（例如本机没有运行 Collector），LastExportErrorAt 是失败时间。
	LastExportError   string
	LastExportErrorAt time.Time
}

// statusErrorMaxRunes 是状态里失败原因中第三方报错原文的最多字符数。
const statusErrorMaxRunes = 500

// runtime 持有本进程当前的指标端点和链路追踪，按设置的变化开关或替换。
type runtime struct {
	mu        sync.Mutex
	isApplied bool
	metrics   metricsRuntime
	tracing   tracingRuntime

	// exportMu 单独保护发送失败记录：替换 provider 时（持有 mu）发完剩余 span 也可能触发失败回调。
	exportMu          sync.Mutex
	lastExportError   string
	lastExportErrorAt time.Time
}

type metricsRuntime struct {
	// registry、provider 在第一次开启指标时创建并接到 GoFrame 的 gmetric；框架指标在进程内只能初始化一次，之后一直保留。
	registry *prometheus.Registry
	provider *gmetricProvider
	server   *http.Server
	// configured 是当前端点按设置监听的地址，listening 是实际监听地址（端口为 0 时由系统分配）。
	configured string
	listening  string
	token      atomic.Pointer[[sha256.Size]byte]
	err        i18n.Message
}

type tracingRuntime struct {
	global      *switchTracerProvider
	provider    *sdktrace.TracerProvider
	sampler     *requestSampler
	endpoint    string
	serviceName string
	percent     int
	err         i18n.Message
}

func newRuntime() *runtime {
	return &runtime{tracing: tracingRuntime{global: &switchTracerProvider{}}}
}

func (r *runtime) apply(ctx context.Context, settings Settings) error {
	if err := settings.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.applyLocked(ctx, settings)
}

func (r *runtime) applyLocked(ctx context.Context, settings Settings) error {
	r.isApplied = true
	return errors.Join(
		r.applyMetrics(ctx, settings.Metrics, settings.Tracing.ServiceName),
		r.applyTracing(ctx, settings.Tracing),
	)
}

func (r *runtime) applied() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.isApplied
}

func (r *runtime) applyDefaultsIfUnset(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isApplied {
		return nil
	}
	return r.applyLocked(ctx, DefaultSettings())
}

// applyMetrics 按设置开关指标端点。改令牌立即生效；改地址先在新地址监听，成功后再关旧的。
func (r *runtime) applyMetrics(ctx context.Context, settings MetricsSettings, serviceName string) error {
	m := &r.metrics
	m.token.Store(tokenDigest(settings.Token))
	if !settings.Enabled {
		m.err = i18n.Message{}
		m.closeServer(ctx)
		return nil
	}
	if m.provider == nil {
		registry, provider, err := newMetricsRegistry(newResource(serviceName))
		if err == nil {
			err = provider.install()
		}
		if err != nil {
			m.err = metricsStartFailure(err)
			return err
		}
		m.registry, m.provider = registry, provider
	}
	if m.server != nil && m.configured == settings.Address {
		m.err = i18n.Message{}
		return nil
	}
	listener, err := net.Listen("tcp", settings.Address)
	if err != nil {
		// 状态里放待翻译的原因（带着地址和系统报错），接口按请求语言渲染；返回和写日志的错误带中文说明。
		m.err = i18n.M("observability.metrics_listen_failed", i18n.Params{"address": settings.Address, "error": err.Error()})
		return gerror.Wrapf(err, "指标端点监听 %s 失败", settings.Address)
	}
	m.closeServer(ctx)
	m.server = serveMetrics(ctx, listener, m.token.Load, m.registry)
	m.configured, m.listening, m.err = settings.Address, listener.Addr().String(), i18n.Message{}
	g.Log().Infof(ctx, "Prometheus 指标端点已启动 address=%s path=%s bearerToken=%t", m.listening, metricsPath, settings.Token != "")
	return nil
}

// metricsStartFailure 是指标端点启动失败时状态里的原因：底层是按编码创建的报错，转成待翻译的文字，
// 第三方库的报错原文去敏、截断后原样带出。
func metricsStartFailure(err error) i18n.Message {
	return i18n.M("observability.metrics_start_failed", i18n.Params{"error": safelog.PublicMessage(err, statusErrorMaxRunes)})
}

func (m *metricsRuntime) closeServer(ctx context.Context) {
	if m.server == nil {
		return
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := m.server.Shutdown(shutdownCtx); err != nil {
		g.Log().Warningf(ctx, "关闭指标端点失败 error=%s", safelog.DiagnosticError(err))
	}
	g.Log().Infof(ctx, "Prometheus 指标端点已关闭 address=%s", m.listening)
	m.server, m.configured, m.listening = nil, "", ""
}

// applyTracing 按设置开关链路追踪。只改采样百分比时原地生效；改上报地址或服务名时换一个 provider，再把旧的剩余 span 发完。
func (r *runtime) applyTracing(ctx context.Context, settings TracingSettings) error {
	t := &r.tracing
	if !settings.Enabled {
		t.err = i18n.Message{}
		r.clearExportError()
		t.close(ctx)
		return nil
	}
	if t.provider != nil && t.endpoint == settings.Endpoint && t.serviceName == settings.ServiceName {
		t.sampler.setPercent(settings.SamplePercent)
		t.percent, t.err = settings.SamplePercent, i18n.Message{}
		return nil
	}
	provider, sampler, err := newTracerProvider(ctx, settings, newResource(settings.ServiceName))
	if err != nil {
		// 与指标端点一样，状态里放待翻译的原因，返回的错误带中文说明。
		t.err = i18n.M("observability.tracing_start_failed", i18n.Params{"error": err.Error()})
		return gerror.Wrap(err, "创建 OTLP 链路导出器失败")
	}
	t.close(ctx)
	t.global.current.Store(provider)
	t.provider, t.sampler = provider, sampler
	t.endpoint, t.serviceName, t.percent, t.err = settings.Endpoint, settings.ServiceName, settings.SamplePercent, i18n.Message{}
	r.clearExportError()
	g.Log().Infof(ctx, "OpenTelemetry 链路追踪已开启 collector=%s samplePercent=%d", endpointHost(settings.Endpoint), settings.SamplePercent)
	return nil
}

// close 停止发出新的 span，并把已经结束的 span 发完。
func (t *tracingRuntime) close(ctx context.Context) {
	if t.provider == nil {
		return
	}
	t.global.current.Store(nil)
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := t.provider.Shutdown(shutdownCtx); err != nil {
		g.Log().Warningf(ctx, "关闭链路追踪失败 error=%s", safelog.DiagnosticError(err))
	}
	g.Log().Infof(ctx, "OpenTelemetry 链路追踪已关闭")
	t.provider, t.sampler, t.endpoint, t.serviceName, t.percent = nil, nil, "", "", 0
}

func (r *runtime) shutdown(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.metrics.closeServer(ctx)
	if r.metrics.provider != nil {
		if err := r.metrics.provider.Shutdown(ctx); err != nil {
			g.Log().Warningf(ctx, "关闭指标导出失败 error=%s", safelog.DiagnosticError(err))
		}
		r.metrics.provider, r.metrics.registry = nil, nil
	}
	r.tracing.close(ctx)
}

func (r *runtime) status() Status {
	r.mu.Lock()
	m, t := &r.metrics, &r.tracing
	status := Status{
		Metrics: MetricsStatus{Running: m.server != nil, Address: m.listening, TokenRequired: m.token.Load() != nil, Error: m.err},
		Tracing: TracingStatus{Running: t.provider != nil, SamplePercent: t.percent, Error: t.err},
	}
	if t.provider != nil {
		status.Tracing.Collector = endpointHost(t.endpoint)
	}
	r.mu.Unlock()
	r.exportMu.Lock()
	status.Tracing.LastExportError, status.Tracing.LastExportErrorAt = r.lastExportError, r.lastExportErrorAt
	r.exportMu.Unlock()
	return status
}

func (r *runtime) recordExportError(err error) {
	r.exportMu.Lock()
	defer r.exportMu.Unlock()
	r.lastExportError, r.lastExportErrorAt = safelog.DiagnosticError(err), time.Now()
}

func (r *runtime) clearExportError() {
	r.exportMu.Lock()
	defer r.exportMu.Unlock()
	r.lastExportError, r.lastExportErrorAt = "", time.Time{}
}

func newResource(serviceName string) *resource.Resource {
	return resource.NewSchemaless(
		attribute.String("service.name", serviceName),
		attribute.String("service.version", buildinfo.Version),
	)
}
