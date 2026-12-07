package notification

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type botRoundTrip func(*http.Request) (*http.Response, error)

func (f botRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBotProtocolsAndOutcomes(t *testing.T) {
	for _, kind := range []string{"telegram", "lark", "wecom", "dingtalk", "webhook"} {
		t.Run(kind, func(t *testing.T) {
			config := BotConfig{Channel: kind, Token: "123456:fake_token", ChatID: "-1001234", Secret: "fixture-secret"}
			config.Endpoint = map[string]string{"lark": "https://open.larksuite.com/open-apis/bot/v2/hook/fixture", "wecom": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=fixture", "dingtalk": "https://oapi.dingtalk.com/robot/send?access_token=fixture", "webhook": "https://example.com/notify"}[kind]
			for _, outcome := range []struct {
				code         int
				body, status string
				lost         bool
			}{
				{200, map[string]string{"telegram": `{"ok":true,"result":{"message_id":1}}`, "lark": `{"code":0}`, "wecom": `{"errcode":0}`, "dingtalk": `{"errcode":0}`, "webhook": `{}`}[kind], "sent", false},
				{200, `{"ok":false,"error_code":400,"code":19001,"errcode":400}`, "failed", false},
				{400, `{}`, "failed", false}, {503, `{}`, "unknown", false},
				{200, `{}`, "unknown", false}, {200, `broken`, "unknown", false}, {0, "", "unknown", true},
			} {
				if kind == "webhook" && outcome.code == 200 {
					outcome.status = "sent"
				}
				client := &http.Client{Transport: botRoundTrip(func(r *http.Request) (*http.Response, error) {
					if r.Method != "POST" || r.Header.Get("Idempotency-Key") != "notification-1-1" {
						t.Fatal("missing method/idempotency")
					}
					var payload map[string]any
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Fatal(err)
					}
					if kind == "telegram" && (payload["chat_id"] != config.ChatID || payload["text"] != "标题\n\n正文") {
						t.Fatal("incorrect Telegram payload")
					}
					if kind == "lark" && (payload["msg_type"] != "text" || payload["sign"] == "" || payload["timestamp"] == "") {
						t.Fatal("missing Lark text/signature")
					}
					if kind == "dingtalk" && (r.URL.Query().Get("sign") == "" || r.URL.Query().Get("timestamp") == "") {
						t.Fatal("missing DingTalk signature")
					}
					if kind == "webhook" && (r.Header.Get("Authorization") != "Bearer "+config.Token || r.Header.Get("X-Vogo-Signature") == "") {
						t.Fatal("missing webhook auth")
					}
					if outcome.lost {
						return nil, errors.New("lost acknowledgement with secret")
					}
					return &http.Response{StatusCode: outcome.code, Body: io.NopCloser(strings.NewReader(outcome.body)), Header: http.Header{}}, nil
				})}
				status, err := sendBot(context.Background(), client, config, "notification-1-1", "标题", "正文", time.Unix(1700000000, 0))
				if status != outcome.status {
					t.Fatalf("%d %s: got %s want %s (%v)", outcome.code, outcome.body, status, outcome.status, err)
				}
				if err != nil && strings.Contains(err.Error(), "fixture") {
					t.Fatal("secret leak")
				}
			}
		})
	}
}

func TestBotRejectsUnsafeConfigurationAndOversize(t *testing.T) {
	for _, config := range []BotConfig{
		{Channel: "lark", Endpoint: "https://evil.example/open-apis/bot/v2/hook/key"},
		{Channel: "wecom", Endpoint: "https://qyapi.weixin.qq.com.evil.example/cgi-bin/webhook/send?key=x"},
		{Channel: "dingtalk", Endpoint: "http://oapi.dingtalk.com/robot/send?access_token=x"},
		{Channel: "webhook", Endpoint: "https://127.0.0.1/private"},
		{Channel: "telegram", Token: "token/../../other", ChatID: "0"},
	} {
		if ValidateBotConfig(config) == nil {
			t.Fatalf("accepted unsafe %s", config.Channel)
		}
	}
	if ValidateBotContent("wecom", "标题", strings.Repeat("字", 700)) == nil {
		t.Fatal("accepted overlong WeCom text")
	}
}
