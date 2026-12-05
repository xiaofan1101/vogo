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
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/inputerror"
	"vogo/internal/security/outboundhttp"
)

const maxResponseBytes = 64 * 1024

type uncertainDeliveryError struct{ error }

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
		return fmt.Errorf("Webhook 地址不安全")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("Webhook 正文序列化失败")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, receiver, strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("Webhook 请求创建失败")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Vogo-Monitor/1.0")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	response, err := outboundhttp.NewClient(policy, 10*time.Second).Do(request)
	if err != nil {
		return fmt.Errorf("Webhook 请求失败")
	}
	defer response.Body.Close()
	read, err := io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil || read > maxResponseBytes {
		return fmt.Errorf("Webhook 响应读取失败")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Webhook 返回非成功状态码")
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

func loadSMTPConfig(ctx context.Context) SMTPConfig {
	readString := func(key string) string {
		value, _ := g.Cfg().Get(ctx, "jobCenter.alert.smtp."+key)
		return strings.TrimSpace(value.String())
	}
	port, _ := g.Cfg().Get(ctx, "jobCenter.alert.smtp.port", 587)
	return SMTPConfig{Host: readString("host"), Port: port.Int(), Username: readString("username"),
		Password: readString("password"), From: readString("from"), TLSMode: strings.ToLower(readString("tlsMode")),
		ServerName: readString("serverName")}
}

func SendEmail(ctx context.Context, receiver, subject, content string) error {
	return sendEmail(ctx, loadSMTPConfig(ctx), receiver, subject, content, nil)
}

// PlatformEmailReady 报告平台 SMTP 配置（jobCenter.alert.smtp.*）是否完整，可以用 SendEmail 发信。
func PlatformEmailReady(ctx context.Context) bool {
	return loadSMTPConfig(ctx).validate() == nil
}

// validate 检查发信必需的配置项；只报告缺什么，不带出任何配置值。
func (c SMTPConfig) validate() error {
	if c.Host == "" || c.Port < 1 || c.Port > 65535 || c.From == "" ||
		(c.TLSMode != "tls" && c.TLSMode != "starttls") || (c.Username == "") != (c.Password == "") {
		return fmt.Errorf("SMTP 配置不完整")
	}
	if err := ValidateReceiver("email", c.From); err != nil {
		return fmt.Errorf("SMTP 发件人地址无效")
	}
	return nil
}

// SendEmailWithConfig uses a tenant-owned, decrypted configuration without
// changing process-global configuration or keeping a database transaction open.
func SendEmailWithConfig(ctx context.Context, config SMTPConfig, receiver, subject, content string) error {
	cidrs, err := g.Cfg().Get(ctx, "security.outboundHttp.allowedPrivateCidrs")
	if err != nil {
		return fmt.Errorf("SMTP 出站策略读取失败")
	}
	policy, err := outboundhttp.NewPolicy(nil, cidrs.Strings())
	if err != nil {
		return fmt.Errorf("SMTP 出站策略无效")
	}
	return sendEmail(ctx, config, receiver, subject, content, policy.DialContext)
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
		return fmt.Errorf("SMTP 地址不可用或不符合出站策略")
	}
	_ = connection.SetDeadline(deadline)
	if config.TLSMode == "tls" {
		secure := tls.Client(connection, tlsConfig)
		if err := secure.HandshakeContext(ctx); err != nil {
			_ = connection.Close()
			return fmt.Errorf("SMTP TLS 握手失败")
		}
		connection = secure
	}
	client, err := smtp.NewClient(connection, config.Host)
	if err != nil {
		_ = connection.Close()
		return fmt.Errorf("SMTP 会话创建失败")
	}
	if config.TLSMode == "starttls" {
		if supported, _ := client.Extension("STARTTLS"); !supported {
			_ = client.Close()
			return fmt.Errorf("SMTP 服务端不支持 STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			_ = client.Close()
			return fmt.Errorf("SMTP STARTTLS 握手失败")
		}
	}

	defer client.Close()
	return deliverSMTP(client, config, receiver, subject, content)
}

func deliverSMTP(client *smtp.Client, config SMTPConfig, receiver, subject, content string) error {
	if config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", config.Username, config.Password, config.Host)); err != nil {
			return fmt.Errorf("SMTP 认证失败")
		}
	}
	if err := client.Mail(config.From); err != nil {
		return fmt.Errorf("SMTP 发件人被拒绝")
	}
	if err := client.Rcpt(receiver); err != nil {
		return fmt.Errorf("SMTP 收件人被拒绝")
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP 邮件正文传输失败")
	}
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
		config.From, receiver, mime.QEncoding.Encode("UTF-8", subject), content)
	if _, err = io.WriteString(writer, message); err != nil {
		_ = writer.Close()
		return &uncertainDeliveryError{fmt.Errorf("SMTP 邮件正文传输结果未确认")}
	}
	if err = writer.Close(); err != nil {
		return &uncertainDeliveryError{fmt.Errorf("SMTP 邮件提交结果未确认")}
	}
	_ = client.Quit()
	return nil
}
