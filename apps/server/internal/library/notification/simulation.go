package notification

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
)

type simulationTransport func(*http.Request) (*http.Response, error)

func (f simulationTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// SimulateBot executes the real encoder/acknowledgement path with an in-memory
// transport and fixture credentials. It cannot reach DNS, a socket or a supplier.
func SimulateBot(ctx context.Context, channel, title, content, outcome string) (string, string, error) {
	c := BotConfig{Channel: channel, Token: "123456:simulation", ChatID: "-10012345", Secret: "simulation"}
	c.Endpoint = map[string]string{"lark": "https://open.larksuite.com/open-apis/bot/v2/hook/simulation", "wecom": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=simulation", "dingtalk": "https://oapi.dingtalk.com/robot/send?access_token=simulation", "webhook": "https://example.invalid/notification"}[channel]
	request := ""
	client := &http.Client{Transport: simulationTransport(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		var data map[string]any
		_ = json.Unmarshal(body, &data)
		delete(data, "sign")
		raw, _ := json.MarshalIndent(data, "", "  ")
		request = string(raw)
		if outcome == "timeout" {
			return nil, gerror.New("simulated lost acknowledgement")
		}
		status := 200
		ack := map[string]string{"telegram": `{"ok":true,"result":{"message_id":1}}`, "lark": `{"code":0}`, "wecom": `{"errcode":0}`, "dingtalk": `{"errcode":0}`, "webhook": `{}`}[channel]
		if outcome == "rejected" {
			status = 400
			ack = `{}`
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(ack))}, nil
	})}
	status, err := sendBot(ctx, client, c, "notification-simulation", title, content, time.Unix(1700000000, 0))
	if request == "" {
		return "", "", err
	}
	return status, request, nil
}
