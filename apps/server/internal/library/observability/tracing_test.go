package observability

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

const attackerTraceParent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

func newTestTracerProvider(t *testing.T, samplePercent int) (*sdktrace.TracerProvider, *tracetest.InMemoryExporter) {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	provider, _ := newSampledProvider(redactingExporter{next: exporter}, samplePercent, resource.Empty())
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	return provider, exporter
}

func TestRequestSamplerSamplesRequestsByRatio(t *testing.T) {
	for _, tc := range []struct {
		percent int
		want    bool
	}{{percent: 100, want: true}, {percent: 0, want: false}} {
		provider, _ := newTestTracerProvider(t, tc.percent)
		tracer := provider.Tracer("test")

		ctx, request := tracer.Start(context.Background(), "/api/v1/health", trace.WithSpanKind(trace.SpanKindServer))
		_, query := tracer.Start(ctx, "Query", trace.WithSpanKind(trace.SpanKindClient))

		if request.SpanContext().IsSampled() != tc.want || query.SpanContext().IsSampled() != tc.want {
			t.Fatalf("percent %d: request sampled=%v, query sampled=%v, want both %v",
				tc.percent, request.SpanContext().IsSampled(), query.SpanContext().IsSampled(), tc.want)
		}
	}
}

// 后台任务挂在启动上下文上：那里的 span 来自 GoFrame 默认的 TracerProvider。即使比例为 1 也不采样，
// 否则所有后台查询共用启动时的 traceId，堆进同一条 trace。
func TestRequestSamplerDropsSpansOutsideRequests(t *testing.T) {
	provider, _ := newTestTracerProvider(t, 100)
	tracer := provider.Tracer("test")
	startup := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = startup.Shutdown(context.Background()) })
	startupCtx, _ := startup.Tracer("gcmd").Start(context.Background(), "vogo-server", trace.WithSpanKind(trace.SpanKindServer))

	_, background := tracer.Start(startupCtx, "Query", trace.WithSpanKind(trace.SpanKindClient))
	_, internal := tracer.Start(context.Background(), "gctx.New")

	if background.SpanContext().IsSampled() {
		t.Error("启动上下文派生的后台查询被采样")
	}
	if internal.SpanContext().IsSampled() {
		t.Error("不是请求入口的根 span 被采样")
	}
}

func TestOutboundTraceContextIgnoresIncomingHeaders(t *testing.T) {
	propagator := outboundTraceContext{}

	ctx := propagator.Extract(context.Background(), propagation.MapCarrier{"traceparent": attackerTraceParent})

	if trace.SpanContextFromContext(ctx).IsValid() {
		t.Fatal("入站 traceparent 不应被读取")
	}
	provider, _ := newTestTracerProvider(t, 100)
	ctx, span := provider.Tracer("test").Start(context.Background(), "/api/v1/health", trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()
	carrier := propagation.MapCarrier{}
	propagator.Inject(ctx, carrier)
	if carrier.Get("traceparent") == "" {
		t.Fatal("出站请求应写入 traceparent")
	}
}
