package observability

import (
	"regexp"
	"testing"

	"github.com/gogf/gf/v2/os/gmetric"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

var hanPattern = regexp.MustCompile(`\p{Han}`)

// 设置校验的报错按编码创建：保存配置时原样返回，页面按请求语言显示，英文界面不出现中文。
func TestValidationErrorsAreKeyedForTheRequestLanguage(t *testing.T) {
	for _, tc := range []struct {
		settings Settings
		key      string
		chinese  string
		english  string
	}{
		{
			settings: withMetrics(MetricsSettings{Enabled: true, Address: "127.0.0.1"}),
			key:      "observability.metrics_address_invalid",
			chinese:  "指标端点监听地址必须是 host:port，例如 127.0.0.1:9464",
			english:  "The metrics endpoint listen address must be host:port, for example 127.0.0.1:9464.",
		},
		{
			settings: withMetrics(MetricsSettings{Enabled: true, Address: "10.0.0.8:9464"}),
			key:      "observability.metrics_token_required",
			chinese:  "指标端点监听地址不是本机地址（127.0.0.1 或 ::1）时必须设置指标访问令牌（至少 32 个字符），抓取时带 Authorization: Bearer <令牌>",
			english:  "When the metrics endpoint listens on an address other than the local host (127.0.0.1 or ::1), set a metrics access token of at least 32 characters. Scrapers must send Authorization: Bearer <token>.",
		},
		{
			settings: withTracing(TracingSettings{Enabled: true, Endpoint: "127.0.0.1:4318", SamplePercent: 10, ServiceName: "vogo"}),
			key:      "observability.tracing_endpoint_invalid",
			chinese:  "链路上报地址必须是 http:// 或 https:// 开头的完整地址，例如 http://127.0.0.1:4318/v1/traces",
			english:  "The trace export endpoint must be a full address starting with http:// or https://, for example http://127.0.0.1:4318/v1/traces.",
		},
	} {
		err := tc.settings.Validate()
		message, ok := inputerror.Message(err)
		if !ok || message.Key != tc.key {
			t.Fatalf("Validate() = %v, want the keyed error %s", err, tc.key)
		}
		if got := i18n.Text(i18n.ZhCN, message.Key, message.Params); got != tc.chinese {
			t.Errorf("%s 中文 = %q, want %q", tc.key, got, tc.chinese)
		}
		if got := i18n.Text(i18n.EnUS, message.Key, message.Params); got != tc.english {
			t.Errorf("%s English = %q, want %q", tc.key, got, tc.english)
		}
	}
}

// 指标端点启动失败时，状态里的原因按查看人的语言显示：按编码创建的报错逐层翻译，第三方原文原样带出。
func TestMetricsStartFailureIsShownInTheViewerLanguage(t *testing.T) {
	performer := &meterPerformer{}
	_, cause := performer.ObservableGaugePerformer("vogo.queue.depth", gmetric.MetricOption{})
	reason := metricsStartFailure(inputerror.Wrap(cause, "observability.metric_init_failed", i18n.Params{"name": "vogo.queue.depth"}))

	chinese := i18n.Text(i18n.ZhCN, reason.Key, reason.Params)
	english := i18n.Text(i18n.EnUS, reason.Key, reason.Params)
	if chinese != "指标端点启动失败：初始化指标 vogo.queue.depth 失败：不支持 gmetric 异步指标 vogo.queue.depth" {
		t.Errorf("中文 = %q", chinese)
	}
	if english != "The metrics endpoint could not start: Failed to initialize the metric vogo.queue.depth: The GoFrame gmetric asynchronous metric vogo.queue.depth is not supported." ||
		hanPattern.MatchString(english) {
		t.Errorf("English = %q", english)
	}
}
