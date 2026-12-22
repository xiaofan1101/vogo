package notification

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/safelog"
)

// redirectingReceiver 模拟要求跳转的接收方：第一个地址回 status，跳转后的地址回 200 并计数。
type redirectingReceiver struct {
	status   int
	followed int
}

func (r *redirectingReceiver) RoundTrip(request *http.Request) (*http.Response, error) {
	status, header := r.status, http.Header{"Location": {"https://final.example/secret-path"}}
	if request.URL.Host == "final.example" {
		r.followed++
		status, header = http.StatusOK, http.Header{}
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(`{}`)), Request: request}, nil
}

// 301、302、303 会把 POST 变成没有内容的 GET，跟着跳转再收到 200 就会把没送到的消息记成已送达；
// 307、308 会把内容和密钥发到配置以外的地址。五种都不跟随，记为明确失败。
func TestWebhooksDoNotFollowRedirects(t *testing.T) {
	senders := map[string]func(*http.Client) error{
		"公告": func(client *http.Client) error {
			status, err := sendEvent(context.Background(), client, EventWebhook{Endpoint: "https://receiver.example/hook"}, "notification-1-1", "标题", "正文", time.Now())
			if status != "failed" {
				return fmt.Errorf("status = %s, want failed (%w)", status, err)
			}
			return err
		},
		"告警": func(client *http.Client) error {
			return sendWebhook(context.Background(), client, "https://receiver.example/hook", "1", map[string]any{"type": "monitor.alert"})
		},
	}
	for name, send := range senders {
		for _, status := range []int{301, 302, 303, 307, 308} {
			t.Run(fmt.Sprintf("%s/%d", name, status), func(t *testing.T) {
				receiver := &redirectingReceiver{status: status}
				err := send(&http.Client{Transport: receiver})
				if receiver.followed != 0 {
					t.Fatalf("the redirect target received %d requests", receiver.followed)
				}
				reason := safelog.PublicMessage(err, 200)
				if reason.Key != "notification.webhook_redirected" || reason.Params["status"] != status {
					t.Fatalf("reason = %#v (%v)", reason, err)
				}
				if IsTemporaryDelivery(err) || IsUncertainDelivery(err) || strings.Contains(err.Error(), "final.example") {
					t.Fatalf("a redirect must be a definite failure without the target address: %v", err)
				}
			})
		}
	}
}
