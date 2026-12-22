package botplatform

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"vogo/internal/library/outboundhttp"
)

// 连不上平台时请求没有发出：消息一定没有送达，是可以重发的失败，不是「结果待确认」。
func TestUnreachablePlatformIsATemporaryFailure(t *testing.T) {
	policy, err := outboundhttp.NewPolicyWithResolver(nil, nil, func(context.Context, string) ([]net.IPAddr, error) {
		return nil, errors.New("no such host")
	})
	if err != nil {
		t.Fatal(err)
	}
	client := newClient(outboundhttp.NewClient(policy, time.Second), time.Now)
	for name, test := range map[string]struct {
		config Config
		target Target
	}{
		"飞书群机器人地址":  {Config{Platform: Feishu, Webhook: WebhookConfig{URL: "https://open.feishu.cn/open-apis/bot/v2/hook/x"}}, Target{Kind: TargetWebhook}},
		"企业微信机器人地址": {Config{Platform: WeCom, Webhook: WebhookConfig{URL: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=x"}}, Target{Kind: TargetWebhook}},
		"Telegram":  {Config{Platform: Telegram, App: AppConfig{Secret: "token"}}, Target{Kind: TargetGroup, ID: "1"}},
	} {
		result := client.Send(context.Background(), test.config, test.target, testMessage, "k")
		if result.Status != StatusFailed || !result.Temporary || result.Reason.Key != "bot.reason_platform_unavailable" {
			t.Errorf("%s: %+v", name, result)
		}
	}
	_, _, err = client.FindUser(context.Background(), Config{Platform: Feishu, App: AppConfig{AppID: "a", Secret: "s"}}, "13800000000", "")
	if !IsTemporary(err) || IsUserNotFound(err) {
		t.Errorf("a failed lookup must be retried later: %v", err)
	}
}
