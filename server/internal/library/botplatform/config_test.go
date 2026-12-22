package botplatform

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestValidateRejectsUnsafeConfiguration(t *testing.T) {
	webhook := func(platform, url string) Config {
		return Config{Platform: platform, Webhook: WebhookConfig{Enabled: true, URL: url}}
	}
	for name, config := range map[string]Config{
		"unknown platform":        {Platform: "slack", App: AppConfig{Enabled: true}},
		"nothing configured":      {Platform: Feishu},
		"foreign host":            webhook(Feishu, "https://evil.example/open-apis/bot/v2/hook/key"),
		"other platform's host":   webhook(Feishu, "https://open.larksuite.com/open-apis/bot/v2/hook/key"),
		"host suffix":             webhook(WeCom, "https://qyapi.weixin.qq.com.evil.example/cgi-bin/webhook/send?key=x"),
		"plain http":              webhook(DingTalk, "http://oapi.dingtalk.com/robot/send?access_token=x"),
		"odd port":                webhook(DingTalk, "https://oapi.dingtalk.com:8443/robot/send?access_token=x"),
		"telegram has no webhook": webhook(Telegram, "https://api.telegram.org/bot1:x/sendMessage"),
		"feishu without secret":   {Platform: Feishu, App: AppConfig{Enabled: true, AppID: "cli_a1b2c3"}},
		"wecom without agent":     {Platform: WeCom, App: AppConfig{Enabled: true, CorpID: "ww12345678", Secret: "s"}},
		"telegram token path":     {Platform: Telegram, App: AppConfig{Enabled: true, Secret: "token/../../other"}},
		"too many groups":         {Platform: Feishu, App: AppConfig{Enabled: true, AppID: "cli_a1b2c3", Secret: "s", Groups: make([]Group, MaxGroups+1)}},
		"empty group id":          {Platform: Feishu, App: AppConfig{Enabled: true, AppID: "cli_a1b2c3", Secret: "s", Groups: []Group{{Name: "x"}}}},
	} {
		if Validate(config) == nil {
			t.Errorf("accepted %s", name)
		}
	}
	for _, config := range []Config{
		webhook(Lark, "https://open.larksuite.com/open-apis/bot/v2/hook/key"),
		{Platform: Telegram, App: AppConfig{Enabled: true, Secret: "123456:abc_DEF", Groups: []Group{{ID: "-1001", Name: "运维"}}}},
		{Platform: WeCom, App: AppConfig{Enabled: true, CorpID: "ww12345678", AgentID: "1000002", Secret: "s"}},
	} {
		if err := Validate(config); err != nil {
			t.Errorf("rejected valid %s: %v", config.Platform, err)
		}
	}
}

func TestKeepSecrets(t *testing.T) {
	previous := Config{Platform: Feishu, Webhook: WebhookConfig{Enabled: true, URL: "https://open.feishu.cn/open-apis/bot/v2/hook/old", Secret: "sign"},
		App: AppConfig{Enabled: true, AppID: "cli_old", Secret: "secret"}}
	kept, err := KeepSecrets(Config{Platform: Feishu, Webhook: WebhookConfig{Enabled: true}, App: AppConfig{Enabled: true, AppID: "cli_old"}}, previous)
	if err != nil || kept.App.Secret != "secret" || kept.Webhook.URL != previous.Webhook.URL || kept.Webhook.Secret != "sign" {
		t.Fatalf("blank fields were not kept: %+v %v", kept, err)
	}
	if _, err = KeepSecrets(Config{Platform: Feishu, App: AppConfig{Enabled: true, AppID: "cli_new"}}, previous); err == nil {
		t.Fatal("saved secret was reused for another app")
	}
	changed, err := KeepSecrets(Config{Platform: Feishu, Webhook: WebhookConfig{Enabled: true, URL: "https://open.feishu.cn/open-apis/bot/v2/hook/new"}, App: AppConfig{AppID: "cli_old"}}, previous)
	if err != nil || changed.Webhook.Secret != "" {
		t.Fatalf("old signing secret followed a new address: %+v %v", changed.Webhook, err)
	}
	if _, err = KeepSecrets(Config{Platform: WeCom}, previous); err == nil {
		t.Fatal("platform was changed in place")
	}
}

func TestPublicHidesSecrets(t *testing.T) {
	view := Public(Config{Platform: DingTalk, Webhook: WebhookConfig{Enabled: true, URL: "https://oapi.dingtalk.com/robot/send?access_token=hidden", Secret: "hidden"},
		App: AppConfig{Enabled: true, AppID: "dingkey", Secret: "hidden", Groups: []Group{{ID: "cid", Name: "群"}}}})
	if !view.Webhook.HasURL || !view.Webhook.HasSecret || !view.App.HasSecret || view.App.AppID != "dingkey" || len(view.App.Groups) != 1 {
		t.Fatalf("%+v", view)
	}
}

func TestTargetsSendToEverythingEnabled(t *testing.T) {
	config := Config{Platform: Feishu, Webhook: WebhookConfig{Enabled: true, URL: "https://open.feishu.cn/open-apis/bot/v2/hook/a"},
		App: AppConfig{Enabled: true, AppID: "cli_a", Groups: []Group{{ID: "oc_1", Name: "一"}, {ID: "oc_2", Name: "二"}}}}
	if got := len(Targets(config)); got != 3 {
		t.Fatalf("both configured: %d targets", got)
	}
	config.App.Enabled = false
	if targets := Targets(config); len(targets) != 1 || targets[0].Kind != TargetWebhook {
		t.Fatalf("webhook only: %+v", targets)
	}
	config.App.Enabled, config.Webhook.Enabled = true, false
	if targets := Targets(config); len(targets) != 2 || targets[0].Kind != TargetGroup {
		t.Fatalf("app only: %+v", targets)
	}
}

func TestTargetKeyIdentifiesTheDestination(t *testing.T) {
	first := Config{Platform: Feishu, Webhook: WebhookConfig{URL: "https://open.feishu.cn/open-apis/bot/v2/hook/a"}, App: AppConfig{AppID: "cli_a"}}
	other := first
	other.Webhook.URL, other.App.AppID = "https://open.feishu.cn/open-apis/bot/v2/hook/b", "cli_b"
	group := Target{Kind: TargetGroup, ID: "oc_1", Name: "旧名"}
	renamed := Target{Kind: TargetGroup, ID: "oc_1", Name: "新名"}
	if TargetKey(first, group) != TargetKey(first, renamed) {
		t.Fatal("renaming a group changed its key")
	}
	if TargetKey(first, group) == TargetKey(other, group) || TargetKey(first, Target{Kind: TargetWebhook}) == TargetKey(other, Target{Kind: TargetWebhook}) {
		t.Fatal("different destinations share a key")
	}
	if key := TargetKey(first, Target{Kind: TargetWebhook}); strings.Contains(key, "open-apis") || len(key) > 64 {
		t.Fatalf("key exposes the address or is too long: %s", key)
	}
}

func TestContentLimits(t *testing.T) {
	long := Message{Title: "标题", Content: strings.Repeat("字", 700), OccurredAt: testMessage.OccurredAt}
	if ValidateContent(WeCom, TargetGroup, long) == nil {
		t.Fatal("accepted overlong WeCom text")
	}
	if err := ValidateContent(DingTalk, TargetGroup, long); err != nil {
		t.Fatal(err)
	}
	text := renderText(WeCom, TargetGroup, long)
	if len(text) > 2048 || !utf8.ValidString(text) || !strings.Contains(text, "内容过长，已截断") || !strings.HasSuffix(text, "2023-11-14 22:13:20 (UTC+00:00)") {
		t.Fatalf("truncated text is %d bytes: %q", len(text), text[len(text)-80:])
	}
}

func TestIsGroupBotURL(t *testing.T) {
	for address, want := range map[string]bool{
		"https://open.feishu.cn/open-apis/bot/v2/hook/x": true, "https://OPEN.larksuite.com/open-apis/bot/v2/hook/x": true,
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=x": true, "https://oapi.dingtalk.com/robot/send?access_token=x": true,
		"https://example.com/robot/send": false, "https://open.feishu.cn/other": false, "::": false,
	} {
		if got := IsGroupBotURL(address); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
}
