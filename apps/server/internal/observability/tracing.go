package observability

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/gogf/gf/v2/errors/gerror"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/embedded"
	"go.opentelemetry.io/otel/trace/noop"
)

// newTracerProvider 创建导出到 OTLP/HTTP 的 SDK provider，导出前经 redactingExporter 脱敏；采样规则见 requestSampler。
func newTracerProvider(ctx context.Context, settings TracingSettings, res *resource.Resource) (*sdktrace.TracerProvider, *requestSampler, error) {
	// 不传鉴权请求头：上报给本机的 OpenTelemetry Collector 或 Jaeger。
	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(settings.Endpoint))
	if err != nil {
		return nil, nil, gerror.Wrap(err, "创建 OTLP 链路导出器失败")
	}
	provider, sampler := newSampledProvider(redactingExporter{next: exporter}, settings.SamplePercent, res)
	return provider, sampler, nil
}

// newSampledProvider 用批量处理器导出，返回 provider 和可以在运行中改比例的采样器。
func newSampledProvider(exporter sdktrace.SpanExporter, samplePercent int, res *resource.Resource) (*sdktrace.TracerProvider, *requestSampler) {
	sampler := &requestSampler{}
	sampler.setPercent(samplePercent)
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sampler),
		sdktrace.WithBatcher(exporter),
	)
	sampler.owner = provider
	return provider, sampler
}

// requestSampler 只采样 HTTP 请求链路：
//   - 请求入口 span（SpanKindServer）按 traceId 比例抽样。入站的 traceparent 不会被读取（见 outboundTraceContext），
//     traceId 总是本进程随机生成，公网客户端无法指定 traceId 来强制采样；
//   - 同一请求里的子 span（数据库、Redis 等）跟随本 provider 创建的父 span 的决定；
//   - 其余 span 不采样，主要是后台任务：它们挂在启动上下文上（GoFrame 默认 TracerProvider 创建的 span），
//     共用启动时的 traceId，按比例抽中一次就会把所有后台查询一直堆进同一条 trace。
type requestSampler struct {
	// ratio 是按比例抽样的 sdktrace.Sampler，改采样百分比时整体替换。
	ratio atomic.Value
	// owner 是使用本采样器的 provider，用来分辨父 span 是否来自本 provider。
	owner *sdktrace.TracerProvider
}

func (s *requestSampler) setPercent(percent int) {
	s.ratio.Store(sdktrace.TraceIDRatioBased(float64(percent) / 100))
}

func (s *requestSampler) ratioSampler() sdktrace.Sampler {
	return s.ratio.Load().(sdktrace.Sampler)
}

func (s *requestSampler) ShouldSample(parameters sdktrace.SamplingParameters) sdktrace.SamplingResult {
	parent := trace.SpanFromContext(parameters.ParentContext)
	parentContext := parent.SpanContext()
	if provider, ok := parent.TracerProvider().(*sdktrace.TracerProvider); ok && provider == s.owner && parentContext.IsValid() {
		return samplingResult(parentContext.IsSampled(), parentContext.TraceState())
	}
	if parameters.Kind != trace.SpanKindServer {
		return samplingResult(false, parentContext.TraceState())
	}
	return s.ratioSampler().ShouldSample(parameters)
}

func (s *requestSampler) Description() string {
	return fmt.Sprintf("RequestSampler{%s}", s.ratioSampler().Description())
}

func samplingResult(sampled bool, state trace.TraceState) sdktrace.SamplingResult {
	if sampled {
		return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample, Tracestate: state}
	}
	return sdktrace.SamplingResult{Decision: sdktrace.Drop, Tracestate: state}
}

// switchTracerProvider 是进程启动时设为全局的 TracerProvider，每次开始 span 时转给当前的 SDK provider；
// 链路追踪关闭时用 noop。GoFrame 等调用方缓存的 tracer 因此也能跟着后台设置开关，不用重启。
type switchTracerProvider struct {
	embedded.TracerProvider
	current atomic.Pointer[sdktrace.TracerProvider]
}

var noopTracerProvider = noop.NewTracerProvider()

func (p *switchTracerProvider) Tracer(name string, options ...trace.TracerOption) trace.Tracer {
	return &switchTracer{provider: p, name: name, options: options}
}

func (p *switchTracerProvider) delegate() trace.TracerProvider {
	if current := p.current.Load(); current != nil {
		return current
	}
	return noopTracerProvider
}

type switchTracer struct {
	embedded.Tracer
	provider *switchTracerProvider
	name     string
	options  []trace.TracerOption
}

func (t *switchTracer) Start(ctx context.Context, spanName string, options ...trace.SpanStartOption) (context.Context, trace.Span) {
	return t.provider.delegate().Tracer(t.name, t.options...).Start(ctx, spanName, options...)
}

// outboundTraceContext 只在本进程发出的请求里写 W3C traceparent，不读取入站请求头：公网客户端带来的 traceparent
// 不会成为父 span，既不能强制采样，也不能把自己指定的 traceId 写进日志。
type outboundTraceContext struct {
	propagation.TraceContext
}

func (outboundTraceContext) Extract(ctx context.Context, _ propagation.TextMapCarrier) context.Context {
	return ctx
}
