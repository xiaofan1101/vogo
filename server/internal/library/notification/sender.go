package notification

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
	"sync/atomic"
	"time"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

const maxResponseBytes = 64 * 1024

// uncertainDeliveryError 标记结果未确认的投递（邮件可能已经送达），调用方不能当成失败重发。
type uncertainDeliveryError struct{ error }

// Unwrap 让写进表的原因（safelog.PublicMessage）取到里面按编码创建的报错。
func (e *uncertainDeliveryError) Unwrap() error { return e.error }

func IsUncertainDelivery(err error) bool {
	var target *uncertainDeliveryError
	return errors.As(err, &target)
}

// ValidateReceiver 校验接收人是否符合渠道格式；不合格时返回按编码创建的输入错误（notification.*），调用方可原样返回给前端。
func ValidateReceiver(channel, receiver string) error {
	receiver = strings.TrimSpace(receiver)
	if receiver == "" || strings.ContainsAny(receiver, "\r\n") {
		return inputerror.Invalid("notification.receiver_invalid")
	}
	switch channel {
	case "inbox":
		id, err := strconv.ParseInt(receiver, 10, 64)
		if err != nil || id <= 0 {
			return inputerror.Invalid("notification.inbox_receiver_invalid")
		}
	case "email":
		address, err := mail.ParseAddress(receiver)
		if err != nil || address.Name != "" || address.Address != receiver || !strings.Contains(receiver, "@") {
			return inputerror.Invalid("notification.email_receiver_invalid")
		}
	case "webhook":
		parsed, err := url.Parse(receiver)
		if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
			return inputerror.Invalid("notification.webhook_receiver_invalid")
		}
	default:
		return inputerror.Invalid("notification.channel_unsupported")
	}
	return nil
}

func SendWebhook(ctx context.Context, receiver, idempotencyKey string, payload map[string]any) error {
	if err := ValidateReceiver("webhook", receiver); err != nil {
		return err
	}
	policy, err := outboundhttp.NewPolicy(nil, nil)
	if err != nil {
		return err
	}
	if err = policy.ValidateURL(ctx, receiver); err != nil {
		return inputerror.Internal("notification.webhook_unsafe")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return inputerror.Internal("notification.webhook_marshal_failed")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, receiver, strings.NewReader(string(body)))
	if err != nil {
		return inputerror.Internal("notification.webhook_request_invalid")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Vogo-Monitor/1.0")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	response, err := outboundhttp.NewClient(policy, 10*time.Second).Do(request)
	if err != nil {
		return inputerror.Internal("notification.webhook_request_failed")
	}
	defer response.Body.Close()
	read, err := io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil || read > maxResponseBytes {
		return inputerror.Internal("notification.webhook_response_unreadable")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return inputerror.Internal("notification.webhook_status_failed")
	}
	return nil
}

type SMTPConfig struct {
	Host       string
	Port       int
	Username   string
	Password   string
	From       string
	TLSMode    string
	ServerName string
}

// platformSMTPSource 返回平台发件账户（后台「系统配置」的邮件发送，只有平台能改，密码已解密），由启动代码用
// SetPlatformSMTPSource 登记。每次发信时调用，读的是后台配置的当前值；没有登记时按没有设置处理，SendEmail 报告配置不完整。
var platformSMTPSource atomic.Pointer[func(context.Context) SMTPConfig]

// SetPlatformSMTPSource 登记平台发件账户的来源，SendEmail 和 PlatformEmailReady 每次调用时从它读取。
func SetPlatformSMTPSource(source func(context.Context) SMTPConfig) {
	platformSMTPSource.Store(&source)
}

func loadSMTPConfig(ctx context.Context) SMTPConfig {
	source := platformSMTPSource.Load()
	if source == nil {
		return SMTPConfig{}
	}
	config := (*source)(ctx)
	config.TLSMode = strings.ToLower(strings.TrimSpace(config.TLSMode))
	return config
}

// SendEmail 用平台发件账户发信。
func SendEmail(ctx context.Context, receiver, subject, content string) error {
	return sendEmail(ctx, loadSMTPConfig(ctx), receiver, subject, content, nil)
}

// PlatformEmailReady 报告平台发件账户是否完整，可以用 SendEmail 发信。
func PlatformEmailReady(ctx context.Context) bool {
	return loadSMTPConfig(ctx).validate() == nil
}

// validate 检查发信必需的配置项；只报告缺什么，不带出任何配置值。
func (c SMTPConfig) validate() error {
	if c.Host == "" || c.Port < 1 || c.Port > 65535 || c.From == "" ||
		(c.TLSMode != "tls" && c.TLSMode != "starttls") || (c.Username == "") != (c.Password == "") {
		return inputerror.Internal("notification.smtp_config_incomplete")
	}
	if err := ValidateReceiver("email", c.From); err != nil {
		return inputerror.Internal("notification.smtp_sender_invalid")
	}
	return nil
}

// SendEmailWithConfig uses a tenant-owned, decrypted configuration without
// changing process-global configuration or keeping a database transaction open.
// A private-network SMTP server is reachable only inside the deployment
// allowlist's CIDRs (platform backend configuration).
func SendEmailWithConfig(ctx context.Context, config SMTPConfig, receiver, subject, content string) error {
	return sendEmail(ctx, config, receiver, subject, content, outboundhttp.DeploymentDialPolicy().DialContext)
}

func sendEmail(ctx context.Context, config SMTPConfig, receiver, subject, content string, dial func(context.Context, string, string) (net.Conn, error)) error {
	if err := ValidateReceiver("email", receiver); err != nil {
		return err
	}
	if err := config.validate(); err != nil {
		return err
	}
	serverName := config.ServerName
	if serverName == "" {
		serverName = config.Host
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: serverName}
	address := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	deadline := time.Now().Add(10 * time.Second)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}

	if dial == nil {
		dial = (&net.Dialer{Timeout: 10 * time.Second}).DialContext
	}
	connection, err := dial(ctx, "tcp", address)
	if err != nil {
		return inputerror.Internal("notification.smtp_address_unavailable")
	}
	_ = connection.SetDeadline(deadline)
	if config.TLSMode == "tls" {
		secure := tls.Client(connection, tlsConfig)
		if err := secure.HandshakeContext(ctx); err != nil {
			_ = connection.Close()
			return inputerror.Internal("notification.smtp_tls_handshake_failed")
		}
		connection = secure
	}
	client, err := smtp.NewClient(connection, config.Host)
	if err != nil {
		_ = connection.Close()
		return inputerror.Internal("notification.smtp_session_failed")
	}
	if config.TLSMode == "starttls" {
		if supported, _ := client.Extension("STARTTLS"); !supported {
			_ = client.Close()
			return inputerror.Internal("notification.smtp_starttls_unsupported")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			_ = client.Close()
			return inputerror.Internal("notification.smtp_starttls_failed")
		}
	}

	defer client.Close()
	return deliverSMTP(client, config, receiver, subject, content)
}

func deliverSMTP(client *smtp.Client, config SMTPConfig, receiver, subject, content string) error {
	if config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", config.Username, config.Password, config.Host)); err != nil {
			return inputerror.Internal("notification.smtp_auth_failed")
		}
	}
	if err := client.Mail(config.From); err != nil {
		return inputerror.Internal("notification.smtp_sender_rejected")
	}
	if err := client.Rcpt(receiver); err != nil {
		return inputerror.Internal("notification.smtp_recipient_rejected")
	}
	writer, err := client.Data()
	if err != nil {
		return inputerror.Internal("notification.smtp_data_failed")
	}
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
		config.From, receiver, mime.QEncoding.Encode("UTF-8", subject), content)
	if _, err = io.WriteString(writer, message); err != nil {
		_ = writer.Close()
		return &uncertainDeliveryError{inputerror.Internal("notification.smtp_data_unconfirmed")}
	}
	if err = writer.Close(); err != nil {
		return &uncertainDeliveryError{inputerror.Internal("notification.smtp_submit_unconfirmed")}
	}
	_ = client.Quit()
	return nil
}
