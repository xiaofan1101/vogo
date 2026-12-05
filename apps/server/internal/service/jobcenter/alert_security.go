package jobcenter

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/model/entity"
)

const (
	alertChannelInbox   = "inbox"
	alertChannelEmail   = "email"
	alertChannelWebhook = "webhook"

	// maxAlertReceiversPerRule 是单条告警规则的接收人上限。每个接收人一条投递事件，
	// 上限连同冷却下限一起约束一次执行失败最多产生的外发量。
	maxAlertReceiversPerRule = 20
	// minAlertCooldownSeconds 是同一规则、同一接收人两次告警的最短间隔，防止高频失败的任务借告警刷屏。
	minAlertCooldownSeconds = 60
	// maxAlertJobNameRunes 是告警正文中任务名称的长度上限，与任务名称字段的长度一致。
	maxAlertJobNameRunes = 128
)

var forbiddenAlertNetworks = parseAlertNetworks([]string{
	"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
	"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
	"64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:2::/48",
	"2001:db8::/32", "2001:10::/28", "2001:20::/28", "2002::/16", "3fff::/20", "5f00::/16", "fec0::/10",
})

type alertIPResolver interface {
	LookupIP(ctx context.Context, network, host string) ([]net.IP, error)
}

type webhookEndpoint struct {
	URL      *url.URL
	Hostname string
	Port     string
	IPs      []net.IP
}

func normalizeAlertEventTypes(values []string) ([]string, error) {
	allowed := map[string]struct{}{"failed": {}, "timed_out": {}}
	return normalizeAllowedAlertValues(values, allowed)
}

func normalizeAlertTargets(channel string, receivers []string) (string, []string, error) {
	channel = strings.ToLower(strings.TrimSpace(channel))
	if channel != alertChannelEmail && channel != alertChannelWebhook && channel != alertChannelInbox {
		return "", nil, inputError("job.alert_channel_unsupported")
	}
	if len(receivers) == 0 {
		return "", nil, inputError("job.alert_receivers_required")
	}
	if len(receivers) > maxAlertReceiversPerRule {
		return "", nil, inputError("job.alert_receivers_too_many")
	}
	seen := make(map[string]struct{}, len(receivers))
	normalizedReceivers := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		receiver = strings.TrimSpace(receiver)
		if receiver == "" || strings.ContainsAny(receiver, "\r\n") {
			return "", nil, inputError("job.alert_receiver_invalid")
		}
		switch channel {
		case alertChannelInbox:
			id, err := strconv.ParseInt(receiver, 10, 64)
			if err != nil || id <= 0 {
				return "", nil, inputError("job.inbox_receiver_invalid")
			}
			receiver = strconv.FormatInt(id, 10)
		case alertChannelEmail:
			address, parseErr := mail.ParseAddress(receiver)
			if parseErr != nil || address.Name != "" || address.Address != receiver || !strings.Contains(address.Address, "@") {
				return "", nil, inputError("job.email_receiver_invalid")
			}
		case alertChannelWebhook:
			parsed, parseErr := parseWebhookURL(receiver)
			if parseErr != nil {
				return "", nil, parseErr
			}
			receiver = parsed.String()
		}
		dedupeKey := receiver
		if channel == alertChannelEmail {
			dedupeKey = strings.ToLower(receiver)
		}
		if _, ok := seen[dedupeKey]; ok {
			continue
		}
		seen[dedupeKey] = struct{}{}
		normalizedReceivers = append(normalizedReceivers, receiver)
	}
	if len(normalizedReceivers) == 0 {
		return "", nil, inputError("job.alert_receivers_required")
	}
	return channel, normalizedReceivers, nil
}

func normalizeAllowedAlertValues(values []string, allowed map[string]struct{}) ([]string, error) {
	if len(values) == 0 {
		return nil, inputError("job.alert_events_required")
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if _, ok := allowed[value]; !ok {
			return nil, inputError("job.alert_event_type_unsupported")
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result, nil
}

func alertReceiverMatchesChannel(channel, receiver string) bool {
	_, _, err := normalizeAlertTargets(channel, []string{receiver})
	return err == nil
}

func validateAlertTargetsNetwork(ctx context.Context, channel string, receivers []string, resolver alertIPResolver) error {
	if channel != alertChannelWebhook {
		return nil
	}
	for _, receiver := range receivers {
		if _, err := validateWebhookEndpoint(ctx, receiver, resolver); err != nil {
			return err
		}
	}
	return nil
}

func parseWebhookURL(rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
		return nil, inputError("job.webhook_url_must_be_https")
	}
	if strings.Contains(parsed.Hostname(), "%") {
		return nil, inputError("job.webhook_url_invalid")
	}
	if port := parsed.Port(); port != "" {
		parsedPort, parseErr := strconv.Atoi(port)
		if parseErr != nil || parsedPort < 1 || parsedPort > 65535 {
			return nil, inputError("job.webhook_port_invalid")
		}
	}
	if ip := net.ParseIP(parsed.Hostname()); ip != nil && isForbiddenAlertIP(ip) {
		return nil, inputError("job.webhook_private_address")
	}
	return parsed, nil
}

func validateWebhookEndpoint(ctx context.Context, rawURL string, resolver alertIPResolver) (*webhookEndpoint, error) {
	parsed, err := parseWebhookURL(rawURL)
	if err != nil {
		return nil, err
	}
	hostname := parsed.Hostname()
	var ips []net.IP
	if ip := net.ParseIP(hostname); ip != nil {
		ips = []net.IP{ip}
	} else {
		ips, err = resolver.LookupIP(ctx, "ip", hostname)
		if err != nil || len(ips) == 0 {
			return nil, inputError("job.webhook_dns_failed")
		}
	}
	for _, ip := range ips {
		if isForbiddenAlertIP(ip) {
			return nil, inputError("job.webhook_dns_private")
		}
	}
	port := parsed.Port()
	if port == "" {
		port = "443"
	}
	return &webhookEndpoint{URL: parsed, Hostname: hostname, Port: port, IPs: ips}, nil
}

func isForbiddenAlertIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if !ip.IsGlobalUnicast() || ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return true
	}
	for _, network := range forbiddenAlertNetworks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func parseAlertNetworks(values []string) []*net.IPNet {
	result := make([]*net.IPNet, 0, len(values))
	for _, value := range values {
		_, network, err := net.ParseCIDR(value)
		if err != nil {
			panic("invalid static alert network: " + value)
		}
		result = append(result, network)
	}
	return result
}

type safeWebhookRoundTripper struct {
	resolver alertIPResolver
	timeout  time.Duration
}

func (r *safeWebhookRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	target, err := validateWebhookEndpoint(request.Context(), request.URL.String(), r.resolver)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{
		Proxy:                 nil,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   r.timeout,
		ResponseHeaderTimeout: r.timeout,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: target.Hostname,
		},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var lastErr error
			for _, ip := range target.IPs {
				dialer := &net.Dialer{Timeout: r.timeout}
				connection, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), target.Port))
				if dialErr == nil {
					return connection, nil
				}
				lastErr = dialErr
			}
			return nil, lastErr
		},
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		transport.CloseIdleConnections()
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, internalError("Webhook 请求超时")
		}
		return nil, internalError("Webhook 安全连接失败")
	}
	response.Body = &closeTransportBody{ReadCloser: response.Body, closeTransport: transport.CloseIdleConnections}
	return response, nil
}

type closeTransportBody struct {
	io.ReadCloser
	closeTransport func()
}

func (b *closeTransportBody) Close() error {
	err := b.ReadCloser.Close()
	b.closeTransport()
	return err
}

func sendWebhookAlert(ctx context.Context, event entity.JobAlertEvent, config alertRuntimeConfig) error {
	body, err := json.Marshal(map[string]any{
		"id":          strconv.FormatInt(event.Id, 10),
		"dedupeKey":   event.DedupeKey,
		"eventType":   event.EventType,
		"jobId":       strconv.FormatInt(event.JobId, 10),
		"executionId": strconv.FormatInt(event.ExecutionId, 10),
		"payload":     event.Payload,
	})
	if err != nil {
		return internalError("Webhook 告警序列化失败")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, event.Receiver, strings.NewReader(string(body)))
	if err != nil {
		return internalError("Webhook 请求创建失败")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Vogo-JobCenter/1.0")
	request.Header.Set("Idempotency-Key", event.DedupeKey)
	request.Header.Set("X-Vogo-Alert-Event-Id", strconv.FormatInt(event.Id, 10))
	client := &http.Client{
		Transport: &safeWebhookRoundTripper{resolver: net.DefaultResolver, timeout: config.SendTimeout},
		Timeout:   config.SendTimeout,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= config.MaxRedirects {
				return internalError("Webhook 重定向次数超限")
			}
			return nil
		},
	}
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return internalError("Webhook 请求超时")
		}
		return internalError("Webhook 请求失败")
	}
	defer response.Body.Close()
	readBytes, err := io.Copy(io.Discard, io.LimitReader(response.Body, config.ResponseMaxBytes+1))
	if err != nil {
		return internalError("Webhook 响应读取失败")
	}
	if readBytes > config.ResponseMaxBytes {
		return internalError("Webhook 响应体超过限制")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return internalError("Webhook 返回非成功状态码")
	}
	return nil
}

type smtpAlertConfig struct {
	Host       string
	Port       int
	Username   string
	Password   string
	From       string
	TLSMode    string
	ServerName string
}

func loadSMTPAlertConfig(ctx context.Context) smtpAlertConfig {
	readString := func(key string) string {
		value, _ := g.Cfg().Get(ctx, "jobCenter.alert.smtp."+key)
		return strings.TrimSpace(value.String())
	}
	portValue, _ := g.Cfg().Get(ctx, "jobCenter.alert.smtp.port", 587)
	return smtpAlertConfig{
		Host: readString("host"), Port: portValue.Int(), Username: readString("username"),
		Password: readString("password"), From: readString("from"),
		TLSMode: strings.ToLower(readString("tlsMode")), ServerName: readString("serverName"),
	}
}

func (c smtpAlertConfig) Validate() error {
	if c.Host == "" || c.Port < 1 || c.Port > 65535 || c.From == "" {
		return internalError("SMTP 告警配置不完整")
	}
	if c.TLSMode != "starttls" && c.TLSMode != "tls" {
		return internalError("SMTP 必须配置 TLS 或 STARTTLS")
	}
	if (c.Username == "") != (c.Password == "") {
		return internalError("SMTP 用户名和密码必须同时配置")
	}
	address, err := mail.ParseAddress(c.From)
	if err != nil || address.Name != "" || address.Address != c.From || strings.ContainsAny(c.From, "\r\n") {
		return internalError("SMTP 发件人地址无效")
	}
	return nil
}

func sendSMTPAlert(ctx context.Context, event entity.JobAlertEvent, runtimeConfig alertRuntimeConfig) error {
	config := loadSMTPAlertConfig(ctx)
	if err := config.Validate(); err != nil {
		return err
	}
	if !alertReceiverMatchesChannel(alertChannelEmail, event.Receiver) {
		return internalError("邮件告警接收人无效")
	}
	serverName := config.ServerName
	if serverName == "" {
		serverName = config.Host
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: serverName}
	address := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	deadline := time.Now().Add(runtimeConfig.SendTimeout)
	if deadlineFromContext, ok := ctx.Deadline(); ok && deadlineFromContext.Before(deadline) {
		deadline = deadlineFromContext
	}
	var client *smtp.Client
	if config.TLSMode == "tls" {
		dialer := &tls.Dialer{Config: tlsConfig, NetDialer: &net.Dialer{Timeout: runtimeConfig.SendTimeout}}
		connection, err := dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			return internalError("SMTP TLS 连接失败")
		}
		_ = connection.SetDeadline(deadline)
		client, err = smtp.NewClient(connection, config.Host)
		if err != nil {
			_ = connection.Close()
			return internalError("SMTP 会话创建失败")
		}
	} else {
		dialer := &net.Dialer{Timeout: runtimeConfig.SendTimeout}
		connection, err := dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			return internalError("SMTP 连接失败")
		}
		_ = connection.SetDeadline(deadline)
		client, err = smtp.NewClient(connection, config.Host)
		if err != nil {
			_ = connection.Close()
			return internalError("SMTP 会话创建失败")
		}
		if supported, _ := client.Extension("STARTTLS"); !supported {
			_ = client.Close()
			return internalError("SMTP 服务端不支持 STARTTLS")
		}
		if err = client.StartTLS(tlsConfig); err != nil {
			_ = client.Close()
			return internalError("SMTP STARTTLS 握手失败")
		}
	}
	defer client.Close()
	if config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", config.Username, config.Password, config.Host)); err != nil {
			return internalError("SMTP 认证失败")
		}
	}
	if err := client.Mail(config.From); err != nil {
		return internalError("SMTP 发件人被拒绝")
	}
	if err := client.Rcpt(event.Receiver); err != nil {
		return internalError("SMTP 收件人被拒绝")
	}
	writer, err := client.Data()
	if err != nil {
		return internalError("SMTP 邮件正文传输失败")
	}
	message := buildAlertEmail(config.From, event)
	if _, err = io.WriteString(writer, message); err != nil {
		_ = writer.Close()
		return internalError("SMTP 邮件正文传输失败")
	}
	if err = writer.Close(); err != nil {
		return internalError("SMTP 邮件提交失败")
	}
	_ = client.Quit()
	return nil
}

// alertMessage 是告警正文允许出现的全部内容：任务名、执行 ID、状态和时间。
// 正文从这些字段逐项生成，不拼接事件载荷，Agent 上报的错误等外部文本不会进入邮件或站内信。
type alertMessage struct {
	JobName     string
	ExecutionId int64
	Status      string
	OccurredAt  string
}

func alertMessageFromEvent(event entity.JobAlertEvent) alertMessage {
	message := alertMessage{ExecutionId: event.ExecutionId, Status: event.EventType}
	if event.Payload != nil {
		message.JobName = sanitizeAlertText(event.Payload.Get("jobName").String(), maxAlertJobNameRunes)
		if occurredAt, err := time.Parse(time.RFC3339, event.Payload.Get("occurredAt").String()); err == nil {
			message.OccurredAt = occurredAt.UTC().Format(time.RFC3339)
		}
	}
	if message.OccurredAt == "" && event.CreatedAt != nil {
		message.OccurredAt = event.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	return message
}

// sanitizeAlertText 把控制字符替换成空格并限制长度，任务名只作为正文中的一行纯文本。
func sanitizeAlertText(value string, maxRunes int) string {
	runes := make([]rune, 0, min(len(value), maxRunes))
	for _, char := range value {
		if len(runes) >= maxRunes {
			break
		}
		if unicode.IsControl(char) {
			char = ' '
		}
		runes = append(runes, char)
	}
	return strings.TrimSpace(string(runes))
}

// body 按给定换行符生成正文；邮件使用 CRLF，站内信使用 LF。
func (m alertMessage) body(lineBreak string) string {
	return strings.Join([]string{
		"任务名称: " + m.JobName,
		"执行 ID: " + strconv.FormatInt(m.ExecutionId, 10),
		"执行状态: " + m.Status,
		"发生时间: " + m.OccurredAt,
		"请登录后台在“任务中心 / 执行记录”中查看执行详情。",
	}, lineBreak) + lineBreak
}

func buildAlertEmail(from string, event entity.JobAlertEvent) string {
	subject := mime.QEncoding.Encode("UTF-8", fmt.Sprintf("[Vogo] 任务执行告警: %s", event.EventType))
	return fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMessage-ID: <vogo-alert-%d@vogo.local>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		from, event.Receiver, subject, event.Id, alertMessageFromEvent(event).body("\r\n"))
}
