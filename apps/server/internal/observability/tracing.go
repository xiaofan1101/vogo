package observability

import (
	"context"
	"fmt"
	"net/url"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"vogo/internal/security/safelog"
)

// startTracing 把全局 TracerProvider 换成导出到 OTLP/HTTP 的 SDK 实现。之后 GoFrame 的 HTTP Server、数据库和 Redis
// 会在 span 里记录详细内容，全部经 redactingExporter 脱敏后再发出。
func startTracing(ctx context.Context, config TracingConfig, res *resource.Resource) (func(context.Context) error, error) {
	// 鉴权请求头（厂商的 API Key 等）用 OpenTelemetry 标准环境变量 OTEL_EXPORTER_OTLP_TRACES_HEADERS 提供，导出器自动读取。
	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(config.Endpoint))
	if err != nil {
		return nil, gerror.Wrap(err, "创建 OTLP 链路导出器失败")
	}
	provider := newTracerProvider(redactingExporter{next: exporter}, config.SampleRatio, res)
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		g.Log().Warningf(ctx, "OpenTelemetry 链路导出失败 error=%s", safelog.DiagnosticError(err))
	}))
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(outboundTraceContext{})
	g.Log().Infof(ctx, "OpenTelemetry 链路追踪已开启 collector=%s sampleRatio=%g", endpointHost(config.Endpoint), config.SampleRatio)
	return provider.Shutdown, nil
}

// newTracerProvider 用批量处理器导出；采样规则见 requestSampler。
func newTracerProvider(exporter sdktrace.SpanExporter, sampleRatio float64, res *resource.Resource) *sdktrace.TracerProvider {
	sampler := &requestSampler{ratio: sdktrace.TraceIDRatioBased(sampleRatio)}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sampler),
		sdktrace.WithBatcher(exporter),
	)
	sampler.owner = provider
	return provider
}

// requestSampler 只采样 HTTP 请求链路：
//   - 请求入口 span（SpanKindServer）按 traceId 比例抽样。入站的 traceparent 不会被读取（见 outboundTraceContext），
//     traceId 总是本进程随机生成，公网客户端无法指定 traceId 来强制采样；
//   - 同一请求里的子 span（数据库、Redis 等）跟随本 provider 创建的父 span 的决定；
//   - 其余 span 不采样，主要是后台任务：它们挂在启动上下文上（GoFrame 默认 TracerProvider 创建的 span），
//     共用启动时的 traceId，按比例抽中一次就会把所有后台查询一直堆进同一条 trace。
type requestSampler struct {
	ratio sdktrace.Sampler
	// owner 是使用本采样器的 provider，用来分辨父 span 是否来自本 provider。
	owner *sdktrace.TracerProvider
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
	return s.ratio.ShouldSample(parameters)
}

func (s *requestSampler) Description() string {
	return fmt.Sprintf("RequestSampler{%s}", s.ratio.Description())
}

func samplingResult(sampled bool, state trace.TraceState) sdktrace.SamplingResult {
	if sampled {
		return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample, Tracestate: state}
	}
	return sdktrace.SamplingResult{Decision: sdktrace.Drop, Tracestate: state}
}

// outboundTraceContext 只在本进程发出的请求里写 W3C traceparent，不读取入站请求头：公网客户端带来的 traceparent
// 不会成为父 span，既不能强制采样，也不能把自己指定的 traceId 写进日志。
type outboundTraceContext struct {
	propagation.TraceContext
}

func (outboundTraceContext) Extract(ctx context.Context, _ propagation.TextMapCarrier) context.Context {
	return ctx
}

// endpointHost 只返回协议和主机，日志不记录路径（厂商的上报地址可能带鉴权路径）。
func endpointHost(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}
