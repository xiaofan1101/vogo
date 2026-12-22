package botplatform

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

func feishuBase(platform string) string {
	return "https://" + webhookEndpoints[platform].host + "/open-apis"
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func (c *Client) requestFeishuToken(ctx context.Context, config Config) response {
	return c.call(ctx, http.MethodPost, feishuBase(config.Platform)+"/auth/v3/tenant_access_token/internal", nil,
		map[string]string{"app_id": config.App.AppID, "app_secret": config.App.Secret})
}

// feishuPost 是飞书富文本。正文放在 text 标签里，标签内的文字不会被解析成链接或 @；系统拼的链接另起一段，用 a 标签。
func feishuPost(platform, kind string, message Message) map[string]any {
	content := [][]map[string]string{{{"tag": "text", "text": renderBody(platform, kind, message)}}}
	if message.Link.URL != "" {
		content = append(content, []map[string]string{{"tag": "a", "text": message.Link.Text, "href": message.Link.URL}})
	}
	return map[string]any{"zh_cn": map[string]any{"title": message.Title, "content": content}}
}

func (c *Client) sendFeishu(ctx context.Context, config Config, token string, target Target, message Message, sendKey string) Result {
	idType := "chat_id"
	if target.Kind == TargetUser {
		idType = "open_id"
	}
	content, err := json.Marshal(feishuPost(config.Platform, target.Kind, message))
	if err != nil {
		return contentRejected()
	}
	// uuid 相同的请求 1 小时内最多成功一条，网络中断后重试不会重复。
	reply := c.call(ctx, http.MethodPost, feishuBase(config.Platform)+"/im/v1/messages?receive_id_type="+idType, bearer(token),
		map[string]string{"receive_id": target.ID, "msg_type": "post", "content": string(content), "uuid": sendKey})
	return reply.outcome(config.Platform, reply.code() == "0")
}

func (c *Client) sendFeishuWebhook(ctx context.Context, config Config, message Message) Result {
	payload := map[string]any{"msg_type": "post", "content": map[string]any{"post": feishuPost(config.Platform, TargetWebhook, message)}}
	if config.Webhook.Secret != "" {
		stamp := strconv.FormatInt(c.now().Unix(), 10)
		payload["timestamp"] = stamp
		// 飞书的加签以「时间戳 + 换行 + 密钥」为键、空内容为原文。
		payload["sign"] = base64.StdEncoding.EncodeToString(hmacSHA256(stamp+"\n"+config.Webhook.Secret, ""))
	}
	reply := c.call(ctx, http.MethodPost, config.Webhook.URL, nil, payload)
	return reply.outcome(config.Platform, reply.code() == "0")
}

func (c *Client) listFeishuGroups(ctx context.Context, config Config, token string) ([]Group, Result) {
	groups, pageToken := []Group{}, ""
	for range maxGroupPages {
		query := url.Values{"page_size": {strconv.Itoa(groupPageSize)}}
		if pageToken != "" {
			query.Set("page_token", pageToken)
		}
		reply := c.call(ctx, http.MethodGet, feishuBase(config.Platform)+"/im/v1/chats?"+query.Encode(), bearer(token), nil)
		var data struct {
			Data struct {
				Items []struct {
					ChatID string `json:"chat_id"`
					Name   string `json:"name"`
					Status string `json:"chat_status"`
				} `json:"items"`
				HasMore   bool   `json:"has_more"`
				PageToken string `json:"page_token"`
			} `json:"data"`
		}
		if result := reply.outcome(config.Platform, reply.code() == "0" && reply.decode(&data)); result.Status != StatusSent {
			return nil, result
		}
		for _, item := range data.Data.Items {
			if item.ChatID != "" && (item.Status == "" || item.Status == "normal") {
				groups = append(groups, Group{ID: item.ChatID, Name: item.Name})
			}
		}
		if !data.Data.HasMore || data.Data.PageToken == "" || data.Data.PageToken == pageToken {
			break
		}
		pageToken = data.Data.PageToken
	}
	return groups, sent()
}

func (c *Client) findFeishuUser(ctx context.Context, config Config, token, phone, email string) (string, int, Result) {
	payload := map[string][]string{}
	if phone != "" {
		payload["mobiles"] = []string{phone}
	}
	if email != "" {
		payload["emails"] = []string{email}
	}
	reply := c.call(ctx, http.MethodPost, feishuBase(config.Platform)+"/contact/v3/users/batch_get_id?user_id_type=open_id", bearer(token), payload)
	var data struct {
		Data struct {
			Users []struct {
				UserID string `json:"user_id"`
				Mobile string `json:"mobile"`
			} `json:"user_list"`
		} `json:"data"`
	}
	if result := reply.outcome(config.Platform, reply.code() == "0" && reply.decode(&data)); result.Status != StatusSent {
		return "", 0, result
	}
	// 手机号查到的优先；手机号和邮箱指向不同的人时，以手机号为准。
	byEmail := ""
	for _, user := range data.Data.Users {
		if user.UserID != "" && user.Mobile != "" {
			return user.UserID, 0, sent()
		}
		if user.UserID != "" && byEmail == "" {
			byEmail = user.UserID
		}
	}
	if byEmail != "" {
		return byEmail, 0, sent()
	}
	return "", 1, sent()
}
