package notification

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

// EventWebhook 是通知渠道里的通用 Webhook：把公告按本项目的 JSON 格式发给一个 HTTPS 地址。
// 企业聊天软件的群机器人地址不认这个格式，用 library/botplatform。
type EventWebhook struct{ Endpoint, Token, Secret string }

// maxEventContentBytes 是标题加正文的长度上限。
const maxEventContentBytes = 20000

func ValidateHTTPSAddress(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || strings.ContainsAny(address, "\r\n\t ") {
		return inputerror.Invalid("notification.address_https_required")
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && (!ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
		return inputerror.Invalid("notification.address_private")
	}
	if strings.EqualFold(u.Hostname(), "localhost") {
		return inputerror.Invalid("notification.address_localhost")
	}
	return nil
}

func ValidateEventWebhook(webhook EventWebhook) error {
	if strings.ContainsAny(webhook.Token+webhook.Secret, "\r\n") {
		return inputerror.Invalid("notification.webhook_secret_invalid")
	}
	return ValidateHTTPSAddress(webhook.Endpoint)
}

func ValidateEventContent(title, content string) error {
	if len(title)+len(content) > maxEventContentBytes {
		return inputerror.Invalid("notification.message_too_long")
	}
	if strings.TrimSpace(content) == "" {
		return inputerror.Invalid("notification.message_content_required")
	}
	return nil
}

func eventRequest(ctx context.Context, webhook EventWebhook, id, title, content string, now time.Time) (*http.Request, error) {
	if err := ValidateEventWebhook(webhook); err != nil {
		return nil, err
	}
	if err := ValidateEventContent(title, content); err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]any{"id": id, "title": title, "content": content, "event": "notification.published"})
	if err != nil {
		return nil, gerror.New("通知序列化失败")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, gerror.New("通知请求创建失败")
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "Vogo-Notification/1.0")
	req.Header.Set("Idempotency-Key", id)
	if webhook.Token != "" {
		req.Header.Set("Authorization", "Bearer "+webhook.Token)
	}
	if webhook.Secret != "" {
		stamp := strconv.FormatInt(now.Unix(), 10)
		mac := hmac.New(sha256.New, []byte(webhook.Secret))
		_, _ = mac.Write([]byte(stamp + "." + string(body)))
		req.Header.Set("X-Vogo-Timestamp", stamp)
		req.Header.Set("X-Vogo-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	return req, nil
}

// webhookRequestError 是没有收到 Webhook 响应的报错：请求确定没有发出的是明确失败，发出之后的超时和断开标记为结果未确认。
func webhookRequestError(err error) error {
	switch {
	case outboundhttp.IsBlocked(err):
		return inputerror.Internal("notification.webhook_unsafe")
	case outboundhttp.IsRetryable(err):
		return TemporaryDelivery(inputerror.Internal("notification.webhook_unreachable"))
	case outboundhttp.IsNotSent(err):
		return inputerror.Internal("notification.webhook_certificate_invalid")
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return &uncertainDeliveryError{inputerror.Internal("notification.webhook_timeout")}
	}
	return &uncertainDeliveryError{inputerror.Internal("notification.webhook_disconnected")}
}

// SendEvent 发送一条公告事件，返回 sent、failed 或 unknown。
func SendEvent(ctx context.Context, webhook EventWebhook, id, title, content string) (string, error) {
	policy, err := outboundhttp.NewPolicy(nil, nil)
	if err != nil {
		return "failed", gerror.New("渠道出站策略无效")
	}
	return sendEvent(ctx, outboundhttp.NewClient(policy, 10*time.Second), webhook, id, title, content, time.Now())
}

func sendEvent(ctx context.Context, client *http.Client, webhook EventWebhook, id, title, content string, now time.Time) (string, error) {
	req, err := eventRequest(ctx, webhook, id, title, content, now)
	if err != nil {
		return "failed", err
	}
	response, err := outboundhttp.Do(client, req)
	if err != nil {
		err = webhookRequestError(err)
		if IsUncertainDelivery(err) {
			return "unknown", err
		}
		return "failed", err
	}
	defer response.Body.Close()
	if outboundhttp.IsRedirect(response.StatusCode) {
		return "failed", WebhookRedirected(response.StatusCode)
	}
	status := i18n.Params{"status": response.StatusCode}
	if response.StatusCode == http.StatusTooManyRequests {
		return "failed", TemporaryDelivery(inputerror.Internal("notification.webhook_rejected", status))
	}
	if response.StatusCode >= 400 && response.StatusCode < 500 {
		return "failed", inputerror.Internal("notification.webhook_rejected", status)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "unknown", inputerror.Internal("notification.webhook_status_unconfirmed", status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil || len(body) > maxResponseBytes {
		return "unknown", inputerror.Internal("notification.webhook_response_unreadable")
	}
	return "sent", nil
}
