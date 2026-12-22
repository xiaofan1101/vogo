package jobcenter

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/inputerror"
	"vogo/internal/model/entity"
)

// redirectingReceiver 模拟要求跳转的接收方：第一个地址回 status，跳转后的地址回 200 并计数。
type redirectingReceiver struct {
	status   int
	followed int
}

func (r *redirectingReceiver) RoundTrip(request *http.Request) (*http.Response, error) {
	status, header := r.status, http.Header{"Location": {"https://final.example/"}}
	if request.URL.Host == "final.example" {
		r.followed++
		status, header = http.StatusOK, http.Header{}
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(`{}`)), Request: request}, nil
}

// 接收方要求跳转时告警没有送达：不跟随，记为失败，不能因为跳转后的地址回了 200 就记成已发送。
func TestJobAlertWebhookDoesNotFollowRedirects(t *testing.T) {
	event := entity.JobAlertEvent{Id: 7, DedupeKey: "key", Receiver: "https://receiver.example/hook"}
	config := alertRuntimeConfig{SendTimeout: time.Second, ResponseMaxBytes: 4096}
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			receiver := &redirectingReceiver{status: status}
			err := postWebhookAlert(context.Background(), receiver, event, config)
			if receiver.followed != 0 {
				t.Fatalf("the redirect target received %d requests", receiver.followed)
			}
			if reason, _ := inputerror.Message(err); reason.Key != "notification.webhook_redirected" || reason.Params["status"] != status {
				t.Fatalf("reason = %#v (%v)", reason, err)
			}
		})
	}
}
