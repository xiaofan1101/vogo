package botplatform

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	weComBase = "https://qyapi.weixin.qq.com/cgi-bin/"
	// weComDuplicateSeconds 是重复检查的时间：这段时间内内容完全相同的请求只送达一次。正文带事件时间，不会误伤两次不同的消息。
	weComDuplicateSeconds = 600
	// weComUserNotFound 是按手机号、邮箱查不到人时的错误码。
	weComUserNotFound = "46004"
)

func (c *Client) requestWeComToken(ctx context.Context, config Config) response {
	return c.call(ctx, http.MethodGet, weComBase+"gettoken?"+url.Values{"corpid": {config.App.CorpID}, "corpsecret": {config.App.Secret}}.Encode(), nil, nil)
}

func (c *Client) weCom(ctx context.Context, token, path string, payload any) response {
	return c.call(ctx, http.MethodPost, weComBase+path+"?"+url.Values{"access_token": {token}}.Encode(), nil, payload)
}

func (c *Client) sendWeCom(ctx context.Context, config Config, token string, target Target, message Message) Result {
	text := map[string]string{"content": renderText(WeCom, target.Kind, message)}
	if target.Kind == TargetGroup {
		reply := c.weCom(ctx, token, "appchat/send", map[string]any{"chatid": target.ID, "msgtype": "text", "text": text, "safe": 0})
		return reply.outcome(WeCom, reply.code() == "0")
	}
	agentID, err := strconv.ParseInt(config.App.AgentID, 10, 64)
	if err != nil {
		return credentialsRejected()
	}
	reply := c.weCom(ctx, token, "message/send", map[string]any{"touser": target.ID, "msgtype": "text", "agentid": agentID, "text": text, "safe": 0,
		"enable_duplicate_check": 1, "duplicate_check_interval": weComDuplicateSeconds})
	var data struct {
		InvalidUser    string `json:"invaliduser"`
		UnlicensedUser string `json:"unlicenseduser"`
	}
	result := reply.outcome(WeCom, reply.code() == "0" && reply.decode(&data))
	// 接收人不可用时企业微信仍返回成功，只在这两个字段里说明。
	if result.Status == StatusSent && data.InvalidUser+data.UnlicensedUser != "" {
		return userUnavailable()
	}
	return result
}

func (c *Client) sendWeComWebhook(ctx context.Context, config Config, message Message) Result {
	reply := c.call(ctx, http.MethodPost, config.Webhook.URL, nil,
		map[string]any{"msgtype": "text", "text": map[string]string{"content": renderText(WeCom, TargetWebhook, message)}})
	return reply.outcome(WeCom, reply.code() == "0")
}

func (c *Client) createWeComGroup(ctx context.Context, token, name string, userIDs []string) (Group, Result) {
	reply := c.weCom(ctx, token, "appchat/create", map[string]any{"name": name, "userlist": userIDs})
	var data struct {
		ChatID string `json:"chatid"`
	}
	result := reply.outcome(WeCom, reply.code() == "0" && reply.decode(&data) && data.ChatID != "")
	return Group{ID: data.ChatID, Name: name}, result
}

// findWeComUser 先按手机号、再按邮箱查。每次「查无此人」都计入企业微信的出错次数，所以逐个数出来交给调用方。
func (c *Client) findWeComUser(ctx context.Context, token, phone, email string) (string, int, Result) {
	misses := 0
	for _, lookup := range []struct {
		value, path string
		payload     map[string]any
	}{
		{phone, "user/getuserid", map[string]any{"mobile": phone}},
		{email, "user/get_userid_by_email", map[string]any{"email": email}},
	} {
		if lookup.value == "" {
			continue
		}
		reply := c.weCom(ctx, token, lookup.path, lookup.payload)
		var data struct {
			UserID string `json:"userid"`
		}
		if reply.code() == weComUserNotFound {
			misses++
			continue
		}
		if result := reply.outcome(WeCom, reply.code() == "0" && reply.decode(&data) && data.UserID != ""); result.Status != StatusSent {
			return "", misses, result
		}
		return strings.TrimSpace(data.UserID), misses, sent()
	}
	return "", misses, sent()
}
