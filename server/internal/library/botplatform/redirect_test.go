package botplatform

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// redirectingPlatform 模拟要求跳转的平台：第一个地址回 status，跳转后的地址回 accepted（发送成功）并计数。
type redirectingPlatform struct {
	status   int
	accepted string
	followed int
}

func (p *redirectingPlatform) RoundTrip(request *http.Request) (*http.Response, error) {
	status, header, body := p.status, http.Header{"Location": {"https://final.example/"}}, ""
	if request.URL.Host == "final.example" {
		p.followed++
		status, header, body = http.StatusOK, http.Header{}, p.accepted
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: request}, nil
}

// 平台要求跳转时消息没有发出：不跟随，记为明确失败，不能因为跳转后的地址回了成功就记成已发送。
func TestPlatformsDoNotFollowRedirects(t *testing.T) {
	webhook := func(platform, address string) Config {
		return Config{Platform: platform, Webhook: WebhookConfig{URL: address}}
	}
	for name, test := range map[string]struct {
		config   Config
		target   Target
		accepted string
	}{
		"飞书群机器人地址":   {webhook(Feishu, "https://open.feishu.cn/open-apis/bot/v2/hook/x"), Target{Kind: TargetWebhook}, `{"code":0}`},
		"企业微信群机器人地址": {webhook(WeCom, "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=x"), Target{Kind: TargetWebhook}, `{"errcode":0}`},
		"钉钉群机器人地址":   {webhook(DingTalk, "https://oapi.dingtalk.com/robot/send?access_token=x"), Target{Kind: TargetWebhook}, `{"errcode":0}`},
		"Telegram":   {Config{Platform: Telegram, App: AppConfig{Secret: "token"}}, Target{Kind: TargetGroup, ID: "1"}, `{"ok":true,"result":{"message_id":1}}`},
	} {
		for _, status := range []int{301, 302, 303, 307, 308} {
			t.Run(fmt.Sprintf("%s/%d", name, status), func(t *testing.T) {
				platform := &redirectingPlatform{status: status, accepted: test.accepted}
				result := newClient(&http.Client{Transport: platform}, time.Now).Send(context.Background(), test.config, test.target, testMessage, "k")
				if platform.followed != 0 {
					t.Fatalf("the redirect target received %d requests", platform.followed)
				}
				if result.Status != StatusFailed || result.Temporary || result.Reason.Key != "bot.reason_redirected" || result.Reason.Params["status"] != status {
					t.Fatalf("%+v", result)
				}
			})
		}
	}
}
