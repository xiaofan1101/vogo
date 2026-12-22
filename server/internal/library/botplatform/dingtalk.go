package botplatform

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
)

const dingTalkBase = "https://api.dingtalk.com/v1.0/"

// dingTalkMissingCodes 是按手机号查不到人时的错误码：没有这个用户、企业里没有这个手机号。
var dingTalkMissingCodes = []string{"60121", "40104"}

func (c *Client) requestDingTalkToken(ctx context.Context, config Config) response {
	return c.call(ctx, http.MethodPost, dingTalkBase+"oauth2/accessToken", nil, map[string]string{"appKey": config.App.AppID, "appSecret": config.App.Secret})
}

func (c *Client) sendDingTalk(ctx context.Context, config Config, token string, target Target, message Message) Result {
	param, err := json.Marshal(map[string]string{"content": renderText(DingTalk, target.Kind, message)})
	if err != nil {
		return contentRejected()
	}
	payload := map[string]any{"robotCode": config.App.RobotCode, "msgKey": "sampleText", "msgParam": string(param)}
	path := "robot/groupMessages/send"
	if target.Kind == TargetUser {
		path = "robot/oToMessages/batchSend"
		payload["userIds"] = []string{target.ID}
	} else {
		payload["openConversationId"] = target.ID
	}
	reply := c.call(ctx, http.MethodPost, dingTalkBase+path, map[string]string{"x-acs-dingtalk-access-token": token}, payload)
	var data struct {
		QueryKey string   `json:"processQueryKey"`
		Invalid  []string `json:"invalidStaffIdList"`
		Limited  []string `json:"flowControlledStaffIdList"`
	}
	result := reply.outcome(DingTalk, reply.decode(&data) && data.QueryKey != "")
	if result.Status != StatusSent {
		return result
	}
	// 接收人无效或被限流时钉钉仍返回成功，只在列表里说明。
	if slices.Contains(data.Invalid, target.ID) {
		return userUnavailable()
	}
	if slices.Contains(data.Limited, target.ID) {
		return rateLimited(0)
	}
	return result
}

func (c *Client) sendDingTalkWebhook(ctx context.Context, config Config, message Message) Result {
	target := config.Webhook.URL
	if config.Webhook.Secret != "" {
		parsed, err := url.Parse(target)
		if err != nil {
			return webhookInvalid()
		}
		stamp := strconv.FormatInt(c.now().UnixMilli(), 10)
		query := parsed.Query()
		query.Set("timestamp", stamp)
		query.Set("sign", base64.StdEncoding.EncodeToString(hmacSHA256(config.Webhook.Secret, stamp+"\n"+config.Webhook.Secret)))
		parsed.RawQuery = query.Encode()
		target = parsed.String()
	}
	reply := c.call(ctx, http.MethodPost, target, nil,
		map[string]any{"msgtype": "text", "text": map[string]string{"content": renderText(DingTalk, TargetWebhook, message)}})
	return reply.outcome(DingTalk, reply.code() == "0")
}

func (c *Client) findDingTalkUser(ctx context.Context, token, phone string) (string, int, Result) {
	reply := c.call(ctx, http.MethodPost, "https://oapi.dingtalk.com/topapi/v2/user/getbymobile?"+url.Values{"access_token": {token}}.Encode(), nil,
		map[string]string{"mobile": phone})
	if slices.Contains(dingTalkMissingCodes, reply.code()) {
		return "", 1, sent()
	}
	var data struct {
		Result struct {
			UserID string `json:"userid"`
		} `json:"result"`
	}
	result := reply.outcome(DingTalk, reply.code() == "0" && reply.decode(&data) && data.Result.UserID != "")
	return data.Result.UserID, 0, result
}
