package logforward

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

// Kind 是外发目标的类型。
type Kind string

const (
	Kafka         Kind = "kafka"
	Elasticsearch Kind = "elasticsearch"
	Splunk        Kind = "splunk"
	HTTP          Kind = "http"
)

// Kinds 是支持的目标类型，顺序即页面上的顺序。
var Kinds = []Kind{Kafka, Elasticsearch, Splunk, HTTP}

// SASL 认证方式；空表示不认证。
var saslMechanisms = []string{"", "PLAIN", "SCRAM-SHA-256", "SCRAM-SHA-512"}

// Elasticsearch 的认证方式。
var esAuthModes = []string{"", "none", "apikey", "basic"}

// RequestTimeout 是单次发送等待目标响应的最长时间：目标卡住时不拖住整轮推送。
const RequestTimeout = 10 * time.Second

// Settings 是外发目标的连接设置，不含密钥，原样存进 settings 列。各类型只用到其中一部分。
type Settings struct {
	// Kafka：broker 地址（host:port）、topic、SASL 认证方式和用户名、是否用 TLS。
	Brokers       []string `json:"brokers,omitempty"`
	Topic         string   `json:"topic,omitempty"`
	SASLMechanism string   `json:"saslMechanism,omitempty"`
	TLS           bool     `json:"tls,omitempty"`
	// Username 是 Kafka SASL 或 Elasticsearch basic 认证的用户名。
	Username string `json:"username,omitempty"`
	// URL 是 Elasticsearch 地址、Splunk HEC 地址或通用 HTTP 的接收地址。
	URL string `json:"url,omitempty"`
	// Index 是 Elasticsearch 索引名（可含 {yyyy.MM.dd}，按日志时间展开）或 Splunk index。
	Index string `json:"index,omitempty"`
	// AuthMode 是 Elasticsearch 的认证方式：none、apikey、basic。
	AuthMode string `json:"authMode,omitempty"`
	// SourceType 是 Splunk sourcetype。
	SourceType string `json:"sourceType,omitempty"`
	// HeaderName 是通用 HTTP 带认证值的请求头名，空表示不带。
	HeaderName string `json:"headerName,omitempty"`
}

// Config 是创建发送器需要的全部信息。
type Config struct {
	Kind     Kind
	Settings Settings
	// Secret 是 Kafka 密码、Elasticsearch API Key 或密码、Splunk HEC 令牌、通用 HTTP 请求头的值。
	Secret string
	// Restricted 为 true 时（租户的外发目标）只能连公网地址，且只能用 https：与系统其他外连地址用同一套出站安全检查，
	// 防止借外发探测平台内网。平台的外发目标常在内网，不限制。
	Restricted bool
}

// Sender 把一批日志发给一个目标。返回 nil 表示整批已被目标确认收到。
type Sender interface {
	Send(ctx context.Context, events []Event) error
	Close() error
}

var headerNamePattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// Validate 检查配置是否完整、合法，用于保存前校验；错误是给页面看的编码。
func (c Config) Validate() error {
	switch c.Kind {
	case Kafka:
		return c.validateKafka()
	case Elasticsearch:
		if err := c.validateURL(); err != nil {
			return err
		}
		if strings.TrimSpace(c.Settings.Index) == "" || len(c.Settings.Index) > 128 {
			return inputerror.Invalid("logforward.index_invalid")
		}
		if !slices.Contains(esAuthModes, c.Settings.AuthMode) {
			return inputerror.Invalid("logforward.auth_mode_invalid")
		}
		if c.Settings.AuthMode == "basic" && strings.TrimSpace(c.Settings.Username) == "" {
			return inputerror.Invalid("logforward.username_required")
		}
		if (c.Settings.AuthMode == "apikey" || c.Settings.AuthMode == "basic") && c.Secret == "" {
			return inputerror.Invalid("logforward.secret_required")
		}
		return nil
	case Splunk:
		if err := c.validateURL(); err != nil {
			return err
		}
		if c.Secret == "" {
			return inputerror.Invalid("logforward.secret_required")
		}
		return nil
	case HTTP:
		if err := c.validateURL(); err != nil {
			return err
		}
		if c.Settings.HeaderName != "" && !headerNamePattern.MatchString(c.Settings.HeaderName) {
			return inputerror.Invalid("logforward.header_name_invalid")
		}
		if c.Settings.HeaderName != "" && c.Secret == "" {
			return inputerror.Invalid("logforward.secret_required")
		}
		return nil
	default:
		return inputerror.Invalid("logforward.kind_invalid")
	}
}

func (c Config) validateKafka() error {
	if len(c.Settings.Brokers) == 0 {
		return inputerror.Invalid("logforward.brokers_required")
	}
	for _, broker := range c.Settings.Brokers {
		host, port, err := net.SplitHostPort(strings.TrimSpace(broker))
		if err != nil || host == "" || port == "" {
			return inputerror.Invalid("logforward.broker_invalid")
		}
	}
	if strings.TrimSpace(c.Settings.Topic) == "" || len(c.Settings.Topic) > 249 {
		return inputerror.Invalid("logforward.topic_required")
	}
	if !slices.Contains(saslMechanisms, c.Settings.SASLMechanism) {
		return inputerror.Invalid("logforward.sasl_invalid")
	}
	if c.Settings.SASLMechanism != "" {
		if strings.TrimSpace(c.Settings.Username) == "" {
			return inputerror.Invalid("logforward.username_required")
		}
		if c.Secret == "" {
			return inputerror.Invalid("logforward.secret_required")
		}
	}
	if c.Restricted && !c.Settings.TLS {
		return inputerror.Invalid("logforward.https_required")
	}
	return nil
}

func (c Config) validateURL() error {
	parsed, err := url.Parse(strings.TrimSpace(c.Settings.URL))
	if err != nil || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return inputerror.Invalid("logforward.url_invalid")
	}
	if c.Restricted && parsed.Scheme != "https" {
		return inputerror.Invalid("logforward.https_required")
	}
	return nil
}

// NewSender 按类型创建发送器。调用方先用 Validate 校验配置。
func NewSender(c Config) (Sender, error) {
	client, dial, err := c.transport()
	if err != nil {
		return nil, err
	}
	switch c.Kind {
	case Kafka:
		return newKafkaSender(c, dial)
	case Elasticsearch:
		return &elasticsearchSender{config: c, client: client}, nil
	case Splunk:
		return &splunkSender{config: c, client: client}, nil
	case HTTP:
		return &httpSender{config: c, client: client}, nil
	default:
		return nil, inputerror.Invalid("logforward.kind_invalid")
	}
}

// dialFunc 建立一个网络连接。
type dialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// transport 返回发 HTTP 请求的客户端和建连函数。租户目标走出站安全策略，只能连公网；平台目标可以连任意地址
// （Kafka、ES 常在内网甚至本机），用带超时、不跟随重定向的普通连接。
func (c Config) transport() (*http.Client, dialFunc, error) {
	if c.Restricted {
		policy, err := outboundhttp.NewPolicy(nil, nil)
		if err != nil {
			return nil, nil, err
		}
		return outboundhttp.NewClient(policy, RequestTimeout), policy.DialContext, nil
	}
	dialer := &net.Dialer{Timeout: RequestTimeout}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext
	client := &http.Client{
		Timeout:   RequestTimeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client, dialer.DialContext, nil
}

// closeIdle 关闭 HTTP 客户端的空闲连接。
func closeIdle(client *http.Client) error {
	client.CloseIdleConnections()
	return nil
}
