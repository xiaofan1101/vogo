package botplatform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gorilla/websocket"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

const (
	dingTalkRobotTopic = "/v1.0/im/bot/messages/get"
	// dingTalkGroupConversation 是群聊的会话类型，单聊是 1。
	dingTalkGroupConversation = "2"
	// streamReadLimit 是一帧推送的长度上限。
	streamReadLimit = 1 << 20
	// streamReconnectDelay 是钉钉主动断开后重连前的等待时间，避免反复断开时连续重连。
	streamReconnectDelay = time.Second
)

// BoundGroup 是群里发来绑定数字后得到的群，Sender 是发送人的昵称，给管理员核对。
type BoundGroup struct {
	Group
	Sender string
}

type streamMessage struct {
	Type    string `json:"type"`
	Headers struct {
		Topic     string `json:"topic"`
		MessageID string `json:"messageId"`
	} `json:"headers"`
	Data string `json:"data"`
}

// WaitForGroupCode 用钉钉 Stream 模式等群里 @机器人 发来 code，返回那个群。Server 主动连钉钉，不需要公网回调地址。
// 第一次连上时调用 connected；ctx 结束时断开并返回 ctx 的错误。
func (c *Client) WaitForGroupCode(ctx context.Context, config Config, code string, connected func()) (BoundGroup, error) {
	if config.Platform != DingTalk {
		return BoundGroup{}, inputerror.Invalid("bot.bind_unsupported")
	}
	for first := true; ; first = false {
		connection, err := c.openStream(ctx, config)
		if ctx.Err() != nil {
			return BoundGroup{}, ctx.Err()
		}
		if err != nil {
			return BoundGroup{}, err
		}
		if first {
			connected()
		}
		group, found := readGroupCode(ctx, connection, code)
		if found {
			return group, nil
		}
		select {
		case <-ctx.Done():
			return BoundGroup{}, ctx.Err()
		case <-time.After(streamReconnectDelay):
		}
	}
}

func (c *Client) openStream(ctx context.Context, config Config) (*websocket.Conn, error) {
	reply := c.call(ctx, http.MethodPost, dingTalkBase+"gateway/connections/open", nil, map[string]any{
		"clientId": config.App.AppID, "clientSecret": config.App.Secret, "ua": "vogo-bot/1.0",
		"subscriptions": []map[string]string{{"type": "CALLBACK", "topic": dingTalkRobotTopic}},
	})
	var data struct {
		Endpoint string `json:"endpoint"`
		Ticket   string `json:"ticket"`
	}
	if reply.lost || reply.status != http.StatusOK || !reply.decode(&data) {
		return nil, inputerror.Invalid("bot.bind_connect_failed")
	}
	address, err := streamAddress(data.Endpoint, data.Ticket)
	if err != nil {
		return nil, inputerror.Invalid("bot.bind_connect_failed")
	}
	connection, err := c.dialStream(ctx, address)
	if err != nil {
		return nil, inputerror.Invalid("bot.bind_connect_failed")
	}
	connection.SetReadLimit(streamReadLimit)
	return connection, nil
}

// streamAddress 只接受 dingtalk.com 下的 wss 地址，并带上连接凭证。
func streamAddress(endpoint, ticket string) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "wss" || parsed.User != nil || !strings.HasSuffix(parsed.Hostname(), ".dingtalk.com") || ticket == "" {
		return "", gerror.New("钉钉 Stream 地址无效")
	}
	query := parsed.Query()
	query.Set("ticket", ticket)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func dialDingTalkStream(ctx context.Context, address string) (*websocket.Conn, error) {
	policy, err := outboundhttp.NewPolicy(nil, nil)
	if err != nil {
		return nil, err
	}
	dialer := websocket.Dialer{NetDialContext: policy.DialContext, HandshakeTimeout: requestTimeout}
	connection, _, err := dialer.DialContext(ctx, address, nil)
	return connection, err
}

// readGroupCode 读推送直到收到绑定数字或连接断开。每条推送都应答，否则钉钉会重发。
func readGroupCode(ctx context.Context, connection *websocket.Conn, code string) (BoundGroup, bool) {
	defer connection.Close()
	stop := context.AfterFunc(ctx, func() { _ = connection.Close() })
	defer stop()
	for {
		var message streamMessage
		if connection.ReadJSON(&message) != nil {
			return BoundGroup{}, false
		}
		group, found := matchGroupCode(message, code)
		// 断开通知不需要应答，钉钉随后自己关闭连接。
		if message.Type == "SYSTEM" && message.Headers.Topic == "disconnect" {
			return BoundGroup{}, false
		}
		data := `{"response":null}`
		if message.Type == "SYSTEM" {
			data = message.Data
		}
		_ = connection.SetWriteDeadline(time.Now().Add(requestTimeout))
		err := connection.WriteJSON(map[string]any{"code": http.StatusOK, "message": "OK", "data": data,
			"headers": map[string]string{"messageId": message.Headers.MessageID, "contentType": "application/json"}})
		if found {
			return group, true
		}
		if err != nil {
			return BoundGroup{}, false
		}
	}
}

func matchGroupCode(message streamMessage, code string) (BoundGroup, bool) {
	if message.Type != "CALLBACK" || message.Headers.Topic != dingTalkRobotTopic {
		return BoundGroup{}, false
	}
	var data struct {
		ConversationType  string `json:"conversationType"`
		ConversationID    string `json:"conversationId"`
		ConversationTitle string `json:"conversationTitle"`
		SenderNick        string `json:"senderNick"`
		Text              struct {
			Content string `json:"content"`
		} `json:"text"`
	}
	if json.Unmarshal([]byte(message.Data), &data) != nil || data.ConversationType != dingTalkGroupConversation ||
		data.ConversationID == "" || strings.TrimSpace(data.Text.Content) != code {
		return BoundGroup{}, false
	}
	return BoundGroup{Group: Group{ID: data.ConversationID, Name: data.ConversationTitle}, Sender: data.SenderNick}, true
}
