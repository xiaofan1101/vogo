package botplatform

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"

	"vogo/internal/library/i18n"
)

func hmacSHA256(key, value string) []byte {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

// sendWebhook 发到群机器人地址。发送前再校验一次地址，只发往平台官方域名。
func (c *Client) sendWebhook(ctx context.Context, config Config, message Message) Result {
	if validateWebhook(config.Platform, config.Webhook) != nil {
		return webhookInvalid()
	}
	switch config.Platform {
	case Feishu, Lark:
		return c.sendFeishuWebhook(ctx, config, message)
	case WeCom:
		return c.sendWeComWebhook(ctx, config, message)
	case DingTalk:
		return c.sendDingTalkWebhook(ctx, config, message)
	}
	return failed(i18n.M("bot.webhook_unsupported"))
}
