package observability

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// 后台「系统配置 → 监控」没有保存过、或读取失败时使用的默认值。
const (
	DefaultMetricsAddress  = "127.0.0.1:9464"
	DefaultTracingEndpoint = "http://127.0.0.1:4318/v1/traces"
	DefaultSamplePercent   = 10
	DefaultServiceName     = "vogo-server"
	// MinMetricsTokenLength 是指标访问令牌的最少字符数。
	MinMetricsTokenLength = 32
)

// Settings 是指标端点和链路追踪的设置，由后台「系统配置 → 监控」维护（平台级）。
type Settings struct {
	Metrics MetricsSettings
	Tracing TracingSettings
}

// MetricsSettings 是 Prometheus 指标端点的设置。
type MetricsSettings struct {
	Enabled bool
	// Address 是监听地址 host:port；不是回环地址时必须设置 Token。
	Address string
	// Token 是抓取时要带的 Bearer 令牌，为空表示不校验；只用于比对，打印时只显示是否设置。
	Token string
}

// TracingSettings 是链路追踪的设置。ServiceName 同时作为指标 target_info 的 service_name。
type TracingSettings struct {
	Enabled  bool
	Endpoint string
	// SamplePercent 是按请求抽样的百分比，0 到 100。
	SamplePercent int
	ServiceName   string
}

// DefaultSettings 返回默认设置：指标端点开启且只监听本机（本机 Prometheus 抓取，不需要令牌），链路追踪关闭。
func DefaultSettings() Settings {
	return Settings{
		Metrics: MetricsSettings{Enabled: true, Address: DefaultMetricsAddress},
		Tracing: TracingSettings{Endpoint: DefaultTracingEndpoint, SamplePercent: DefaultSamplePercent, ServiceName: DefaultServiceName},
	}
}

func (s Settings) String() string {
	return fmt.Sprintf("{Metrics:%s Tracing:%+v}", s.Metrics, s.Tracing)
}

// String 只说明是否设置了令牌，避免打印设置时带出令牌。
func (m MetricsSettings) String() string {
	return fmt.Sprintf("{Enabled:%t Address:%s Token:%t}", m.Enabled, m.Address, m.Token != "")
}

// Validate 校验设置。报错按编码创建（提示里用后台的配置项名称，不含令牌），保存配置时原样返回给页面。
func (s Settings) Validate() error {
	if s.Metrics.Enabled {
		if err := s.Metrics.validate(); err != nil {
			return err
		}
	} else if err := validateToken(s.Metrics.Token); err != nil {
		return err
	}
	return s.Tracing.validate()
}

func (m MetricsSettings) validate() error {
	host, err := ValidateMetricsAddress(m.Address)
	if err != nil {
		return err
	}
	if err := validateToken(m.Token); err != nil {
		return err
	}
	if m.Token == "" && !isLoopbackHost(host) {
		return inputerror.Invalid("observability.metrics_token_required", i18n.Params{"min": MinMetricsTokenLength})
	}
	return nil
}

// ValidateMetricsAddress 校验指标端点监听地址的格式，返回其中的主机部分。
func ValidateMetricsAddress(address string) (string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", inputerror.Invalid("observability.metrics_address_invalid", i18n.Params{"example": DefaultMetricsAddress})
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return "", inputerror.Invalid("observability.metrics_port_out_of_range")
	}
	return host, nil
}

func validateToken(token string) error {
	if token != "" && len(token) < MinMetricsTokenLength {
		return inputerror.Invalid("observability.metrics_token_too_short", i18n.Params{"min": MinMetricsTokenLength})
	}
	return nil
}

func (t TracingSettings) validate() error {
	if t.SamplePercent < 0 || t.SamplePercent > 100 {
		return inputerror.Invalid("observability.tracing_sample_percent_out_of_range")
	}
	if strings.TrimSpace(t.ServiceName) == "" {
		return inputerror.Invalid("observability.tracing_service_name_required")
	}
	if t.Enabled {
		return ValidateTracingEndpoint(t.Endpoint)
	}
	return nil
}

// ValidateTracingEndpoint 校验链路上报地址：必须是 http:// 或 https:// 开头的完整地址。
func ValidateTracingEndpoint(endpoint string) error {
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return inputerror.Invalid("observability.tracing_endpoint_invalid", i18n.Params{"example": DefaultTracingEndpoint})
	}
	return nil
}

// IsLoopbackAddress 判断监听地址是否只在本机可达；格式不对时返回 false。
func IsLoopbackAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	return err == nil && isLoopbackHost(host)
}

// isLoopbackHost 只认 IP 字面量：主机名（包括 localhost）和空主机（监听全部网卡）都按非回环处理。
func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// endpointHost 只返回协议和主机，日志和状态不显示路径（厂商的上报地址可能带鉴权路径）。
func endpointHost(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}
