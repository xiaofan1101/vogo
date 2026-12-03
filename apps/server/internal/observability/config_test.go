package observability

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

const validMetricsToken = "0123456789abcdef0123456789abcdef"

func useConfig(t *testing.T, content, token string) {
	t.Helper()
	t.Setenv(MetricsTokenEnv, token)
	adapter, err := gcfg.NewAdapterContent(content)
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

func TestLoadConfigUsesDefaultsWhenSectionsAreMissing(t *testing.T) {
	useConfig(t, "server:\n  address: \":8888\"\n", "")

	config, err := LoadConfig(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Metrics: MetricsConfig{Address: defaultMetricsAddress},
		Tracing: TracingConfig{Endpoint: defaultTracingEndpoint, SampleRatio: defaultSampleRatio, ServiceName: defaultServiceName},
	}
	if config != want {
		t.Fatalf("config = %+v, want %+v", config, want)
	}
}

func TestLoadConfigAcceptsValidSettings(t *testing.T) {
	for name, tc := range map[string]struct {
		config string
		token  string
	}{
		"IPv4 回环不需要令牌": {config: "metrics:\n  enabled: true\n  address: \"127.0.0.1:9464\"\n"},
		"IPv6 回环不需要令牌": {config: "metrics:\n  enabled: true\n  address: \"[::1]:9464\"\n"},
		"非回环地址带令牌":     {config: "metrics:\n  enabled: true\n  address: \"0.0.0.0:9464\"\n", token: validMetricsToken},
		"关闭时不检查地址":     {config: "metrics:\n  enabled: false\n  address: \"0.0.0.0:9464\"\n"},
		"抽样比例 0":       {config: "tracing:\n  enabled: true\n  sampleRatio: 0\n"},
		"抽样比例 1":       {config: "tracing:\n  enabled: true\n  sampleRatio: 1\n"},
		"https 上报地址":   {config: "tracing:\n  enabled: true\n  endpoint: \"https://otlp.example.com/v1/traces\"\n"},
		"关闭时不检查上报地址":   {config: "tracing:\n  enabled: false\n  endpoint: \"not a url\"\n"},
	} {
		t.Run(name, func(t *testing.T) {
			useConfig(t, tc.config, tc.token)
			if _, err := LoadConfig(context.Background()); err != nil {
				t.Fatalf("LoadConfig() error = %v", err)
			}
		})
	}
}

func TestLoadConfigRejectsInvalidSettings(t *testing.T) {
	for name, tc := range map[string]struct {
		config string
		token  string
		want   string
	}{
		"非回环地址缺令牌":    {config: "metrics:\n  enabled: true\n  address: \"0.0.0.0:9464\"\n", want: MetricsTokenEnv},
		"全部网卡缺令牌":     {config: "metrics:\n  enabled: true\n  address: \":9464\"\n", want: MetricsTokenEnv},
		"主机名按非回环处理":   {config: "metrics:\n  enabled: true\n  address: \"localhost:9464\"\n", want: MetricsTokenEnv},
		"令牌太短":        {config: "metrics:\n  enabled: true\n  address: \"127.0.0.1:9464\"\n", token: "short", want: "至少 32 个字符"},
		"地址缺端口":       {config: "metrics:\n  enabled: true\n  address: \"127.0.0.1\"\n", want: "host:port"},
		"端口为 0":       {config: "metrics:\n  enabled: true\n  address: \"127.0.0.1:0\"\n", want: "端口"},
		"抽样比例大于 1":    {config: "tracing:\n  sampleRatio: 1.5\n", want: "sampleRatio"},
		"抽样比例为负":      {config: "tracing:\n  sampleRatio: -0.1\n", want: "sampleRatio"},
		"服务名为空":       {config: "tracing:\n  serviceName: \"\"\n", want: "serviceName"},
		"上报地址不是 http": {config: "tracing:\n  enabled: true\n  endpoint: \"grpc://127.0.0.1:4317\"\n", want: "tracing.endpoint"},
		"上报地址缺主机":     {config: "tracing:\n  enabled: true\n  endpoint: \"http:///v1/traces\"\n", want: "tracing.endpoint"},
	} {
		t.Run(name, func(t *testing.T) {
			useConfig(t, tc.config, tc.token)
			_, err := LoadConfig(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("LoadConfig() error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestLoadConfigErrorNeverContainsTheToken(t *testing.T) {
	const shortSecret = "short-secret-value"
	useConfig(t, "metrics:\n  enabled: true\n  address: \"127.0.0.1:9464\"\n", shortSecret)

	_, err := LoadConfig(context.Background())

	if err == nil || strings.Contains(err.Error(), shortSecret) {
		t.Fatalf("LoadConfig() error = %v, want an error without the token", err)
	}
}

func TestPrintedConfigNeverContainsTheToken(t *testing.T) {
	useConfig(t, "metrics:\n  enabled: true\n", validMetricsToken)
	config, err := LoadConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	for _, printed := range []string{fmt.Sprintf("%v", config), fmt.Sprintf("%+v", config), fmt.Sprint(config.Metrics)} {
		if strings.Contains(printed, validMetricsToken) {
			t.Fatalf("printed config contains the token: %s", printed)
		}
	}
}
