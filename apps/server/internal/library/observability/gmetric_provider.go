package observability

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/os/gmetric"
	"go.opentelemetry.io/otel/attribute"
	otelmetric "go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// gmetricProvider 把 GoFrame 的 gmetric 指标接到 OpenTelemetry SDK 上。
//
// 不用 contrib/metric/otelmetric：它的 WithView 会被内置视图覆盖，创建时又直接用自己的 performer 初始化框架指标，
// 记录前没有机会改写标签。GoFrame 对没有匹配路由的请求把原始路径写进 http.route、把请求头 Host 写进
// server.address，随机路径和 Host 会让序列无限增长，这里在记录前改写（见 labels.go）。
type gmetricProvider struct {
	sdk *sdkmetric.MeterProvider
}

// install 用本 provider 初始化已注册的框架指标（ghttp、gclient 在包初始化时注册）并设为全局，之后 gmetric.IsEnabled 为真。
// 报错按编码创建：失败原因作为参数放进监控状态，后台按查看人的语言显示。
func (p *gmetricProvider) install() error {
	if callbacks := gmetric.GetRegisteredCallbacks(); len(callbacks) > 0 {
		return inputerror.Internal("observability.gmetric_callbacks_registered", i18n.Params{"count": len(callbacks)})
	}
	for _, metric := range gmetric.GetAllMetrics() {
		initializer, ok := metric.(gmetric.MetricInitializer)
		if !ok {
			continue
		}
		if err := initializer.Init(p); err != nil {
			return inputerror.Wrap(err, "observability.metric_init_failed", i18n.Params{"name": metric.Info().Name()})
		}
	}
	p.SetAsGlobal()
	return nil
}

// SetAsGlobal 只设置 gmetric 的全局 provider；不设置 OpenTelemetry 全局 MeterProvider，第三方库的指标不进入端点。
func (p *gmetricProvider) SetAsGlobal() {
	gmetric.SetGlobalProvider(p)
}

func (p *gmetricProvider) MeterPerformer(option gmetric.MeterOption) gmetric.MeterPerformer {
	return &meterPerformer{
		meter:      p.sdk.Meter(option.Instrument, otelmetric.WithInstrumentationVersion(option.InstrumentVersion)),
		constAttrs: toKeyValues(option.Attributes),
		normalize:  labelNormalizerFor(option.Instrument),
	}
}

func (p *gmetricProvider) ForceFlush(ctx context.Context) error {
	return p.sdk.ForceFlush(ctx)
}

func (p *gmetricProvider) Shutdown(ctx context.Context) error {
	return p.sdk.Shutdown(ctx)
}

type meterPerformer struct {
	meter      otelmetric.Meter
	constAttrs []attribute.KeyValue
	normalize  labelNormalizer
}

func (m *meterPerformer) labels(option gmetric.MetricOption) labelSet {
	constAttrs := append(append([]attribute.KeyValue(nil), m.constAttrs...), toKeyValues(option.Attributes)...)
	return labelSet{constAttrs: constAttrs, normalize: m.normalize}
}

func (m *meterPerformer) CounterPerformer(name string, option gmetric.MetricOption) (gmetric.CounterPerformer, error) {
	counter, err := m.meter.Float64Counter(name, otelmetric.WithDescription(option.Help), otelmetric.WithUnit(option.Unit))
	if err != nil {
		return nil, inputerror.Wrap(err, "observability.metric_create_failed", i18n.Params{"name": name})
	}
	return &counterPerformer{counter: counter, labels: m.labels(option)}, nil
}

func (m *meterPerformer) UpDownCounterPerformer(name string, option gmetric.MetricOption) (gmetric.UpDownCounterPerformer, error) {
	counter, err := m.meter.Float64UpDownCounter(name, otelmetric.WithDescription(option.Help), otelmetric.WithUnit(option.Unit))
	if err != nil {
		return nil, inputerror.Wrap(err, "observability.metric_create_failed", i18n.Params{"name": name})
	}
	return &upDownCounterPerformer{counter: counter, labels: m.labels(option)}, nil
}

func (m *meterPerformer) HistogramPerformer(name string, option gmetric.MetricOption) (gmetric.HistogramPerformer, error) {
	options := []otelmetric.Float64HistogramOption{otelmetric.WithDescription(option.Help), otelmetric.WithUnit(option.Unit)}
	if len(option.Buckets) > 0 {
		options = append(options, otelmetric.WithExplicitBucketBoundaries(option.Buckets...))
	}
	histogram, err := m.meter.Float64Histogram(name, options...)
	if err != nil {
		return nil, inputerror.Wrap(err, "observability.metric_create_failed", i18n.Params{"name": name})
	}
	return &histogramPerformer{histogram: histogram, labels: m.labels(option)}, nil
}

// 框架和本项目都没有 gmetric 异步指标；出现时启动失败，而不是静默丢掉。
func (m *meterPerformer) ObservableCounterPerformer(name string, _ gmetric.MetricOption) (gmetric.ObservableMetric, error) {
	return nil, unsupportedObservable(name)
}

func (m *meterPerformer) ObservableUpDownCounterPerformer(name string, _ gmetric.MetricOption) (gmetric.ObservableMetric, error) {
	return nil, unsupportedObservable(name)
}

func (m *meterPerformer) ObservableGaugePerformer(name string, _ gmetric.MetricOption) (gmetric.ObservableMetric, error) {
	return nil, unsupportedObservable(name)
}

func (m *meterPerformer) RegisterCallback(gmetric.Callback, ...gmetric.ObservableMetric) error {
	return inputerror.Internal("observability.gmetric_callback_unsupported")
}

func unsupportedObservable(name string) error {
	return inputerror.Internal("observability.gmetric_observable_unsupported", i18n.Params{"name": name})
}

type counterPerformer struct {
	counter otelmetric.Float64Counter
	labels  labelSet
}

func (c *counterPerformer) Inc(ctx context.Context, option ...gmetric.Option) {
	c.Add(ctx, 1, option...)
}

func (c *counterPerformer) Add(ctx context.Context, increment float64, option ...gmetric.Option) {
	c.counter.Add(ctx, increment, c.labels.measurement(ctx, option))
}

type upDownCounterPerformer struct {
	counter otelmetric.Float64UpDownCounter
	labels  labelSet
}

func (c *upDownCounterPerformer) Inc(ctx context.Context, option ...gmetric.Option) {
	c.Add(ctx, 1, option...)
}

func (c *upDownCounterPerformer) Dec(ctx context.Context, option ...gmetric.Option) {
	c.Add(ctx, -1, option...)
}

func (c *upDownCounterPerformer) Add(ctx context.Context, increment float64, option ...gmetric.Option) {
	c.counter.Add(ctx, increment, c.labels.measurement(ctx, option))
}

type histogramPerformer struct {
	histogram otelmetric.Float64Histogram
	labels    labelSet
}

// Record 没有请求上下文（gmetric 接口如此），改写标签时按没有请求处理。
func (h *histogramPerformer) Record(value float64, option ...gmetric.Option) {
	ctx := context.Background()
	h.histogram.Record(ctx, value, h.labels.measurement(ctx, option))
}

// labelSet 合并指标的固定标签和每次记录的动态标签，再按需改写。
type labelSet struct {
	constAttrs []attribute.KeyValue
	normalize  labelNormalizer
}

func (l labelSet) measurement(ctx context.Context, options []gmetric.Option) otelmetric.MeasurementOption {
	attrs := append([]attribute.KeyValue(nil), l.constAttrs...)
	if len(options) > 0 {
		attrs = append(attrs, toKeyValues(options[0].Attributes)...)
	}
	if l.normalize != nil {
		attrs = l.normalize(ctx, attrs)
	}
	return otelmetric.WithAttributes(attrs...)
}

func toKeyValues(attrs gmetric.Attributes) []attribute.KeyValue {
	result := make([]attribute.KeyValue, 0, len(attrs))
	for _, attr := range attrs {
		result = append(result, toKeyValue(attr.Key(), attr.Value()))
	}
	return result
}

func toKeyValue(key string, value any) attribute.KeyValue {
	switch typed := value.(type) {
	case string:
		return attribute.String(key, typed)
	case bool:
		return attribute.Bool(key, typed)
	case int:
		return attribute.Int(key, typed)
	case int64:
		return attribute.Int64(key, typed)
	case float64:
		return attribute.Float64(key, typed)
	default:
		return attribute.String(key, fmt.Sprint(value))
	}
}
