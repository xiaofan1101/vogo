package notification

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

// Shared-destination channels send once per publication, not once per inbox user.
func IsSharedChannel(channel string) bool {
	switch channel {
	case "telegram", "lark", "wecom", "dingtalk", "webhook":
		return true
	}
	return false
}

type BotConfig struct{ Channel, Endpoint, Token, Secret, ChatID string }

var telegramTokenPattern = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
var telegramChatPattern = regexp.MustCompile(`^(-?[1-9][0-9]*|@[A-Za-z][A-Za-z0-9_]{4,})$`)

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

func ValidateBotConfig(c BotConfig) error {
	if strings.ContainsAny(c.Token+c.Secret, "\r\n") {
		return inputerror.Invalid("notification.bot_secret_invalid")
	}
	if c.Channel == "telegram" {
		if !telegramTokenPattern.MatchString(c.Token) || !telegramChatPattern.MatchString(c.ChatID) {
			return inputerror.Invalid("notification.telegram_config_invalid")
		}
		return nil
	}
	if err := ValidateHTTPSAddress(c.Endpoint); err != nil {
		return err
	}
	u, _ := url.Parse(c.Endpoint)
	standardPort := u.Port() == "" || u.Port() == "443"
	valid := false
	switch c.Channel {
	case "lark":
		valid = (u.Hostname() == "open.feishu.cn" || u.Hostname() == "open.larksuite.com") && strings.HasPrefix(u.Path, "/open-apis/bot/v2/hook/") && len(strings.TrimPrefix(u.Path, "/open-apis/bot/v2/hook/")) > 0 && u.RawQuery == ""
	case "wecom":
		valid = u.Hostname() == "qyapi.weixin.qq.com" && u.Path == "/cgi-bin/webhook/send" && u.Query().Get("key") != ""
	case "dingtalk":
		valid = u.Hostname() == "oapi.dingtalk.com" && u.Path == "/robot/send" && u.Query().Get("access_token") != ""
	case "webhook":
		return nil
	}
	if !valid || !standardPort {
		return inputerror.Invalid("notification.bot_webhook_unofficial")
	}
	return nil
}

func ValidateBotContent(channel, title, content string) error {
	text := title + "\n\n" + content
	limit := 20000
	if channel == "telegram" && utf8.RuneCountInString(text) > 4096 {
		return inputerror.Invalid("notification.telegram_message_too_long")
	}
	if channel == "wecom" {
		limit = 2048
	}
	if len(text) > limit {
		return inputerror.Invalid("notification.message_too_long", i18n.Params{"channel": channel})
	}
	if strings.TrimSpace(content) == "" {
		return inputerror.Invalid("notification.message_content_required")
	}
	return nil
}

func signature(key, value string) []byte {
	m := hmac.New(sha256.New, []byte(key))
	_, _ = m.Write([]byte(value))
	return m.Sum(nil)
}

func botRequest(ctx context.Context, c BotConfig, id, title, content string, now time.Time) (*http.Request, error) {
	if err := ValidateBotConfig(c); err != nil {
		return nil, err
	}
	if err := ValidateBotContent(c.Channel, title, content); err != nil {
		return nil, err
	}
	endpoint := c.Endpoint
	text := title + "\n\n" + content
	payload := map[string]any{}
	switch c.Channel {
	case "telegram":
		endpoint = "https://api.telegram.org/bot" + c.Token + "/sendMessage"
		payload = map[string]any{"chat_id": c.ChatID, "text": text}
	case "lark":
		payload = map[string]any{"msg_type": "text", "content": map[string]string{"text": text}}
		if c.Secret != "" {
			stamp := strconv.FormatInt(now.Unix(), 10)
			payload["timestamp"] = stamp
			payload["sign"] = base64.StdEncoding.EncodeToString(signature(stamp+"\n"+c.Secret, ""))
		}
	case "wecom", "dingtalk":
		payload = map[string]any{"msgtype": "text", "text": map[string]string{"content": text}}
		if c.Channel == "dingtalk" && c.Secret != "" {
			stamp := strconv.FormatInt(now.UnixMilli(), 10)
			u, _ := url.Parse(endpoint)
			q := u.Query()
			q.Set("timestamp", stamp)
			q.Set("sign", base64.StdEncoding.EncodeToString(signature(c.Secret, stamp+"\n"+c.Secret)))
			u.RawQuery = q.Encode()
			endpoint = u.String()
		}
	case "webhook":
		payload = map[string]any{"id": id, "title": title, "content": content, "event": "notification.published"}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, gerror.New("通知序列化失败")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, gerror.New("通知请求创建失败")
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "Vogo-Notification/1.0")
	req.Header.Set("Idempotency-Key", id)
	if c.Channel == "webhook" {
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		if c.Secret != "" {
			stamp := strconv.FormatInt(now.Unix(), 10)
			req.Header.Set("X-Vogo-Timestamp", stamp)
			req.Header.Set("X-Vogo-Signature", "sha256="+hex.EncodeToString(signature(c.Secret, stamp+"."+string(body))))
		}
	}
	return req, nil
}

func SendBot(ctx context.Context, c BotConfig, id, title, content string) (string, error) {
	policy, err := outboundhttp.NewPolicy(nil, nil)
	if err != nil {
		return "failed", gerror.New("渠道出站策略无效")
	}
	return sendBot(ctx, outboundhttp.NewClient(policy, 10*time.Second), c, id, title, content, time.Now())
}

func sendBot(ctx context.Context, client *http.Client, c BotConfig, id, title, content string, now time.Time) (string, error) {
	req, err := botRequest(ctx, c, id, title, content, now)
	if err != nil {
		return "failed", err
	}
	response, err := client.Do(req)
	if err != nil {
		return "unknown", gerror.New("渠道响应未确认")
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 && response.StatusCode < 500 {
		return "failed", gerror.New("渠道拒绝请求")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "unknown", gerror.New("渠道响应未确认")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil || len(body) > maxResponseBytes {
		return "unknown", gerror.New("渠道响应未确认")
	}
	if c.Channel == "webhook" {
		return "sent", nil
	}
	var ack struct {
		OK      *bool `json:"ok"`
		Code    *int  `json:"code"`
		ErrCode *int  `json:"errcode"`
		Result  struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	if json.Unmarshal(body, &ack) != nil {
		return "unknown", gerror.New("渠道响应格式无效")
	}
	if c.Channel == "telegram" && ack.OK != nil {
		if !*ack.OK {
			return "failed", gerror.New("Telegram 拒绝消息")
		}
		if ack.Result.MessageID != 0 {
			return "sent", nil
		}
	}
	code := ack.ErrCode
	if c.Channel == "lark" {
		code = ack.Code
	}
	if c.Channel != "telegram" && code != nil {
		if *code == 0 {
			return "sent", nil
		}
		return "failed", gerror.New("渠道拒绝消息")
	}
	return "unknown", gerror.New("缺少渠道成功回执")
}
