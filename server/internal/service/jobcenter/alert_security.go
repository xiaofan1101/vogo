package jobcenter

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
	"vogo/internal/library/notification"
	"vogo/internal/library/outboundhttp"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/alertbot"
	notificationinbox "vogo/internal/service/notification/inbox"
	systemconfig "vogo/internal/service/system/config"
)

const (
	alertChannelInbox   = "inbox"
	alertChannelEmail   = "email"
	alertChannelWebhook = "webhook"
	alertChannelBot     = alertbot.Channel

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
	if channel != alertChannelEmail && channel != alertChannelWebhook && channel != alertChannelInbox && channel != alertChannelBot {
		return "", nil, inputError("job.alert_channel_unsupported")
	}
	if channel == alertChannelBot {
		// 机器人渠道的接收方另外选（bot_ids、bot_user_ids），不用这份接收人。
		return channel, []string{}, nil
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
			if botplatform.IsGroupBotURL(receiver) {
				return "", nil, inputError("alert_bot.webhook_is_group_bot")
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
	if channel == alertChannelBot {
		return alertbot.IsReceiver(receiver)
	}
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
			return nil, internalError("job.alert_webhook_timeout")
		}
		return nil, internalError("job.alert_webhook_connect_failed")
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
	transport := &safeWebhookRoundTripper{resolver: net.DefaultResolver, timeout: config.SendTimeout}
	return postWebhookAlert(ctx, transport, event, config)
}

func postWebhookAlert(ctx context.Context, transport http.RoundTripper, event entity.JobAlertEvent, config alertRuntimeConfig) error {
	body, err := json.Marshal(map[string]any{
		"id":          strconv.FormatInt(event.Id, 10),
		"dedupeKey":   event.DedupeKey,
		"eventType":   event.EventType,
		"jobId":       strconv.FormatInt(event.JobId, 10),
		"executionId": strconv.FormatInt(event.ExecutionId, 10),
		"payload":     event.Payload,
	})
	if err != nil {
		return internalError("job.alert_webhook_marshal_failed")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, event.Receiver, strings.NewReader(string(body)))
	if err != nil {
		return internalError("notification.webhook_request_invalid")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Vogo-JobCenter/1.0")
	request.Header.Set("Idempotency-Key", event.DedupeKey)
	request.Header.Set("X-Vogo-Alert-Event-Id", strconv.FormatInt(event.Id, 10))
	response, err := outboundhttp.Do(&http.Client{Transport: transport, Timeout: config.SendTimeout}, request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return internalError("job.alert_webhook_timeout")
		}
		return internalError("notification.webhook_request_failed")
	}
	defer response.Body.Close()
	if outboundhttp.IsRedirect(response.StatusCode) {
		return notification.WebhookRedirected(response.StatusCode)
	}
	readBytes, err := io.Copy(io.Discard, io.LimitReader(response.Body, config.ResponseMaxBytes+1))
	if err != nil {
		return internalError("notification.webhook_response_unreadable")
	}
	if readBytes > config.ResponseMaxBytes {
		return internalError("job.alert_webhook_response_too_large")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return internalError("notification.webhook_status_failed")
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

// loadSMTPAlertConfig 读取后台「邮件发送」配置的当前值并解密密码。没有填 SMTP 服务器时发不了邮件，按投递失败处理；
// 其余各项的取值和组合（填了服务器必须填发件人、账号和密码成对、只能 STARTTLS 或 TLS）在保存时已校验。
func loadSMTPAlertConfig(ctx context.Context) (smtpAlertConfig, error) {
	settings := configSvc
	host := settings.PlatformRuntimeString(systemconfig.MailSMTPHostKey)
	if host == "" {
		return smtpAlertConfig{}, internalError("job.alert_smtp_not_configured")
	}
	password, err := settings.PlatformRuntimeSecret(ctx, systemconfig.MailSMTPPasswordKey)
	if err != nil {
		return smtpAlertConfig{}, err
	}
	return smtpAlertConfig{
		Host:       host,
		Port:       settings.PlatformRuntimeInt(systemconfig.MailSMTPPortKey),
		Username:   settings.PlatformRuntimeString(systemconfig.MailSMTPUsernameKey),
		Password:   password,
		From:       settings.PlatformRuntimeString(systemconfig.MailSMTPFromKey),
		TLSMode:    settings.PlatformRuntimeString(systemconfig.MailSMTPTLSModeKey),
		ServerName: settings.PlatformRuntimeString(systemconfig.MailSMTPServerNameKey),
	}, nil
}

func sendSMTPAlert(ctx context.Context, event entity.JobAlertEvent, runtimeConfig alertRuntimeConfig) error {
	config, err := loadSMTPAlertConfig(ctx)
	if err != nil {
		return err
	}
	if !alertReceiverMatchesChannel(alertChannelEmail, event.Receiver) {
		return internalError("job.alert_email_receiver_invalid")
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
	if config.TLSMode == systemconfig.MailSMTPTLSImplicit {
		dialer := &tls.Dialer{Config: tlsConfig, NetDialer: &net.Dialer{Timeout: runtimeConfig.SendTimeout}}
		connection, err := dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			return internalError("job.alert_smtp_tls_connect_failed")
		}
		_ = connection.SetDeadline(deadline)
		client, err = smtp.NewClient(connection, config.Host)
		if err != nil {
			_ = connection.Close()
			return internalError("notification.smtp_session_failed")
		}
	} else {
		dialer := &net.Dialer{Timeout: runtimeConfig.SendTimeout}
		connection, err := dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			return internalError("job.alert_smtp_connect_failed")
		}
		_ = connection.SetDeadline(deadline)
		client, err = smtp.NewClient(connection, config.Host)
		if err != nil {
			_ = connection.Close()
			return internalError("notification.smtp_session_failed")
		}
		if supported, _ := client.Extension("STARTTLS"); !supported {
			_ = client.Close()
			return internalError("notification.smtp_starttls_unsupported")
		}
		if err = client.StartTLS(tlsConfig); err != nil {
			_ = client.Close()
			return internalError("notification.smtp_starttls_failed")
		}
	}
	defer client.Close()
	if config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", config.Username, config.Password, config.Host)); err != nil {
			return internalError("notification.smtp_auth_failed")
		}
	}
	if err := client.Mail(config.From); err != nil {
		return internalError("notification.smtp_sender_rejected")
	}
	if err := client.Rcpt(event.Receiver); err != nil {
		return internalError("notification.smtp_recipient_rejected")
	}
	writer, err := client.Data()
	if err != nil {
		return internalError("notification.smtp_data_failed")
	}
	message := buildAlertEmail(config.From, event)
	if _, err = writer.Write(message); err != nil {
		_ = writer.Close()
		return internalError("notification.smtp_data_failed")
	}
	if err = writer.Close(); err != nil {
		return internalError("job.alert_smtp_submit_failed")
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

// 任务告警站内信的标题和正文编码（正文同时用作告警邮件正文），参数见 alertMessage.params。
const (
	alertInboxTitleKey   = "job.inbox_alert_title"
	alertInboxContentKey = "job.inbox_alert_content"
)

// params 是站内信、邮件标题和正文共用的参数。执行状态是事件类型，已知的类型按查看人的语言翻译，其余原样显示。
func (m alertMessage) params() i18n.Params {
	return i18n.Params{
		"jobName": m.JobName, "executionId": strconv.FormatInt(m.ExecutionId, 10),
		"status": alertEventTypeText(m.Status), "occurredAt": m.OccurredAt,
	}
}

func alertEventTypeText(eventType string) any {
	switch eventType {
	case jobmodel.ExecutionStatusFailed:
		return i18n.M("job.alert_event_type_failed")
	case jobmodel.ExecutionStatusTimedOut:
		return i18n.M("job.alert_event_type_timed_out")
	default:
		return eventType
	}
}

// inboxText 是任务告警站内信：存编码和参数，读出时按查看人的语言渲染。
func (m alertMessage) inboxText() notificationinbox.SystemText {
	return notificationinbox.SystemText{TitleKey: alertInboxTitleKey, ContentKey: alertInboxContentKey, Params: m.params()}
}

// buildAlertEmail 生成告警邮件。收件人的语言无从得知，邮件用默认语言；正文与站内信相同。
// 同一条告警重发时 Message-ID 不变。
func buildAlertEmail(from string, event entity.JobAlertEvent) []byte {
	params := alertMessageFromEvent(event).params()
	return notification.EmailMessage{
		From: from, To: event.Receiver, ID: fmt.Sprintf("vogo-alert-%d@vogo.local", event.Id),
		Subject: i18n.Text(i18n.Default, "job.alert_email_subject", params),
		Content: i18n.Text(i18n.Default, alertInboxContentKey, params),
	}.Encode(time.Now())
}

var configSvc = systemconfig.New()
