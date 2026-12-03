// Package observability 提供 Prometheus 指标端点和 OpenTelemetry 链路追踪。
//
// 指标：GoFrame 内置的 HTTP Server 指标（请求数、耗时、请求与响应字节数，按路由）经 OpenTelemetry SDK 转成
// Prometheus 格式，连同 Go 运行时和进程指标，由单独监听的 /metrics 提供，不经过主 Server 和反向代理。
// 链路追踪：只采样 HTTP 请求链路，经 OTLP/HTTP 发给本机的 OpenTelemetry Collector 或 Jaeger，导出前按白名单脱敏。
package observability

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
)

// MetricsTokenEnv 是指标端点的 Bearer 令牌。监听非回环地址时必填；只从环境变量读取，不写进配置文件和日志。
const MetricsTokenEnv = "VOGO_METRICS_TOKEN"

const (
	minMetricsTokenLength  = 32
	defaultMetricsAddress  = "127.0.0.1:9464"
	defaultTracingEndpoint = "http://127.0.0.1:4318/v1/traces"
	defaultSampleRatio     = 0.1
	defaultServiceName     = "vogo-server"
)

// Config 是 metrics、tracing 两节配置。
type Config struct {
	Metrics MetricsConfig
	Tracing TracingConfig
}

// MetricsConfig 是指标端点的配置。
type MetricsConfig struct {
	Enabled bool
	Address string
	// token 来自环境变量 VOGO_METRICS_TOKEN，为空表示不校验；只用于比对，不输出。
	token string
}

// String 只说明是否设置了令牌，避免打印配置时带出令牌。
func (c MetricsConfig) String() string {
	return fmt.Sprintf("{Enabled:%t Address:%s BearerToken:%t}", c.Enabled, c.Address, c.token != "")
}

// TracingConfig 是链路追踪的配置。ServiceName 同时作为指标 target_info 的 service_name。
type TracingConfig struct {
	Enabled     bool
	Endpoint    string
	SampleRatio float64
	ServiceName string
}

// LoadConfig 读取并校验 metrics、tracing 配置，配置有误时返回说明原因的错误（不含令牌）。
func LoadConfig(ctx context.Context) (Config, error) {
	reader := configReader{ctx: ctx}
	config := Config{
		Metrics: MetricsConfig{
			Enabled: reader.get("metrics.enabled", false).Bool(),
			Address: strings.TrimSpace(reader.get("metrics.address", defaultMetricsAddress).String()),
			token:   strings.TrimSpace(os.Getenv(MetricsTokenEnv)),
		},
		Tracing: TracingConfig{
			Enabled:     reader.get("tracing.enabled", false).Bool(),
			Endpoint:    strings.TrimSpace(reader.get("tracing.endpoint", defaultTracingEndpoint).String()),
			SampleRatio: reader.get("tracing.sampleRatio", defaultSampleRatio).Float64(),
			ServiceName: strings.TrimSpace(reader.get("tracing.serviceName", defaultServiceName).String()),
		},
	}
	if reader.err != nil {
		return Config{}, reader.err
	}
	if err := config.validate(); err != nil {
		return Config{}, err
	}
	return config, nil
}

// configReader 依次读取配置项，记下第一个读取错误。
type configReader struct {
	ctx context.Context
	err error
}

func (r *configReader) get(key string, fallback any) *gvar.Var {
	value, err := g.Cfg().Get(r.ctx, key, fallback)
	if err != nil {
		if r.err == nil {
			r.err = gerror.Wrapf(err, "读取配置 %s 失败", key)
		}
		return gvar.New(fallback)
	}
	return value
}

func (c Config) validate() error {
	if c.Metrics.Enabled {
		if err := c.Metrics.validate(); err != nil {
			return err
		}
	}
	if !(c.Tracing.SampleRatio >= 0 && c.Tracing.SampleRatio <= 1) {
		return gerror.New("tracing.sampleRatio 必须在 0 到 1 之间")
	}
	if c.Tracing.ServiceName == "" {
		return gerror.New("tracing.serviceName 不能为空")
	}
	if c.Tracing.Enabled && !isHTTPURL(c.Tracing.Endpoint) {
		return gerror.New("tracing.endpoint 必须是 http:// 或 https:// 开头的完整地址，例如 http://127.0.0.1:4318/v1/traces")
	}
	return nil
}

func (c MetricsConfig) validate() error {
	host, port, err := net.SplitHostPort(c.Address)
	if err != nil {
		return gerror.Newf("metrics.address 必须是 host:port，例如 %s", defaultMetricsAddress)
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return gerror.New("metrics.address 的端口必须在 1 到 65535 之间")
	}
	if c.token != "" && len(c.token) < minMetricsTokenLength {
		return gerror.Newf("环境变量 %s 至少 %d 个字符", MetricsTokenEnv, minMetricsTokenLength)
	}
	if c.token == "" && !isLoopbackHost(host) {
		return gerror.Newf("metrics.address 不是回环地址（127.0.0.1 或 ::1），必须设置环境变量 %s（至少 %d 个字符），抓取时带 Authorization: Bearer <令牌>",
			MetricsTokenEnv, minMetricsTokenLength)
	}
	return nil
}

// isLoopbackHost 只认 IP 字面量：主机名（包括 localhost）和空主机（监听全部网卡）都按非回环处理。
func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isHTTPURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}
