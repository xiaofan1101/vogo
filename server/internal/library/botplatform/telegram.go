package botplatform

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"vogo/internal/library/outboundhttp"
)

type telegramReply struct {
	OK         *bool `json:"ok"`
	ErrorCode  int   `json:"error_code"`
	Parameters struct {
		RetryAfter int64 `json:"retry_after"`
	} `json:"parameters"`
	Result struct {
		MessageID int64 `json:"message_id"`
		ID        int64 `json:"id"`
	} `json:"result"`
}

func (c *Client) telegram(ctx context.Context, config Config, method string, payload any) (telegramReply, Result) {
	reply := c.call(ctx, http.MethodPost, "https://api.telegram.org/bot"+config.App.Secret+"/"+method, nil, payload)
	var data telegramReply
	if reply.notSent {
		return data, platformBusy()
	}
	if outboundhttp.IsRedirect(reply.status) {
		return data, redirected(reply.status)
	}
	if reply.lost || reply.status >= http.StatusInternalServerError || !reply.decode(&data) || data.OK == nil {
		return data, unconfirmed()
	}
	if *data.OK {
		return data, sent()
	}
	switch data.ErrorCode {
	case http.StatusUnauthorized, http.StatusNotFound:
		return data, credentialsRejected()
	case http.StatusForbidden:
		return data, notInGroup()
	case http.StatusTooManyRequests:
		return data, rateLimited(time.Duration(data.Parameters.RetryAfter) * time.Second)
	default:
		return data, rejected(strconv.Itoa(data.ErrorCode))
	}
}

func (c *Client) sendTelegram(ctx context.Context, config Config, target Target, message Message) Result {
	data, result := c.telegram(ctx, config, "sendMessage", map[string]string{"chat_id": target.ID, "text": renderText(Telegram, target.Kind, message)})
	if result.Status == StatusSent && data.Result.MessageID == 0 {
		return unconfirmed()
	}
	return result
}

func (c *Client) checkTelegram(ctx context.Context, config Config) Result {
	data, result := c.telegram(ctx, config, "getMe", nil)
	if result.Status == StatusUnknown || (result.Status == StatusSent && data.Result.ID == 0) {
		return platformBusy()
	}
	return result
}
