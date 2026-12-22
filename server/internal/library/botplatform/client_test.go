package botplatform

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

type exchange struct {
	path, query string
	header      http.Header
	body        map[string]any
}

type reply struct {
	code int
	body string
	lost bool
}

// fakePlatform 按请求路径给出回复并记下请求，不建立网络连接；同一路径给多个回复时依次使用，最后一个重复使用。
type fakePlatform struct {
	t       *testing.T
	replies map[string][]reply
	calls   []exchange
}

func (f *fakePlatform) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Helper()
	call := exchange{path: r.URL.Host + r.URL.Path, query: r.URL.RawQuery, header: r.Header}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&call.body)
	}
	f.calls = append(f.calls, call)
	queue := f.replies[call.path]
	if len(queue) == 0 {
		f.t.Fatalf("unexpected request %s", call.path)
	}
	next := queue[0]
	if len(queue) > 1 {
		f.replies[call.path] = queue[1:]
	}
	if next.lost {
		return nil, errors.New("connection lost " + r.URL.String())
	}
	return &http.Response{StatusCode: next.code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(next.body))}, nil
}

func (f *fakePlatform) client() *Client {
	return newClient(&http.Client{Transport: f}, func() time.Time { return time.Unix(1700000000, 0) })
}

func (f *fakePlatform) count(path string) int {
	total := 0
	for _, call := range f.calls {
		if call.path == path {
			total++
		}
	}
	return total
}

var testMessage = Message{Title: "CPU 告警", Content: "当前 95%", OccurredAt: time.Unix(1700000000, 0).UTC()}

type appCase struct {
	config              Config
	tokenPath, sendPath string
	token, sent         string
}

func appCases() map[string]appCase {
	return map[string]appCase{
		Feishu: {
			config:    Config{Platform: Feishu, App: AppConfig{Enabled: true, AppID: "cli_a1b2c3", Secret: "feishu-secret"}},
			tokenPath: "open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal", sendPath: "open.feishu.cn/open-apis/im/v1/messages",
			token: `{"code":0,"tenant_access_token":"t-1","expire":7200}`, sent: `{"code":0,"data":{"message_id":"om_1"}}`,
		},
		Lark: {
			config:    Config{Platform: Lark, App: AppConfig{Enabled: true, AppID: "cli_a1b2c3", Secret: "lark-secret"}},
			tokenPath: "open.larksuite.com/open-apis/auth/v3/tenant_access_token/internal", sendPath: "open.larksuite.com/open-apis/im/v1/messages",
			token: `{"code":0,"tenant_access_token":"t-1","expire":7200}`, sent: `{"code":0,"data":{"message_id":"om_1"}}`,
		},
		WeCom: {
			config:    Config{Platform: WeCom, App: AppConfig{Enabled: true, CorpID: "ww12345678", AgentID: "1000002", Secret: "wecom-secret"}},
			tokenPath: "qyapi.weixin.qq.com/cgi-bin/gettoken", sendPath: "qyapi.weixin.qq.com/cgi-bin/appchat/send",
			token: `{"errcode":0,"access_token":"t-1","expires_in":7200}`, sent: `{"errcode":0,"errmsg":"ok"}`,
		},
		DingTalk: {
			config:    Config{Platform: DingTalk, App: AppConfig{Enabled: true, AppID: "dingkey123", RobotCode: "dingkey123", Secret: "ding-secret"}},
			tokenPath: "api.dingtalk.com/v1.0/oauth2/accessToken", sendPath: "api.dingtalk.com/v1.0/robot/groupMessages/send",
			token: `{"accessToken":"t-1","expireIn":7200}`, sent: `{"processQueryKey":"k1"}`,
		},
	}
}

func TestAppGroupMessageOutcomes(t *testing.T) {
	rejected := map[string]reply{
		Feishu: {code: 400, body: `{"code":230002,"msg":"bot out of group fixture"}`}, Lark: {code: 400, body: `{"code":230002}`},
		WeCom: {code: 200, body: `{"errcode":86008}`}, DingTalk: {code: 400, body: `{"code":"group.disbanded"}`},
	}
	limited := map[string]reply{
		Feishu: {code: 400, body: `{"code":230020}`}, Lark: {code: 429, body: `{"code":99991400}`},
		WeCom: {code: 200, body: `{"errcode":45009}`}, DingTalk: {code: 400, body: `{"code":"send.too.fast"}`},
	}
	for platform, tc := range appCases() {
		for name, item := range map[string]struct {
			reply  reply
			status string
			reason string
		}{
			"sent":        {reply{code: 200, body: tc.sent}, StatusSent, ""},
			"rejected":    {rejected[platform], StatusFailed, "bot.reason_not_in_group"},
			"limited":     {limited[platform], StatusRetry, "bot.reason_rate_limited"},
			"server down": {reply{code: 503, body: `{}`}, StatusUnknown, "bot.reason_unconfirmed"},
			"broken":      {reply{code: 200, body: `broken`}, StatusUnknown, "bot.reason_unconfirmed"},
			"lost":        {reply{lost: true}, StatusUnknown, "bot.reason_unconfirmed"},
		} {
			t.Run(platform+" "+name, func(t *testing.T) {
				fake := &fakePlatform{t: t, replies: map[string][]reply{tc.tokenPath: {{code: 200, body: tc.token}}, tc.sendPath: {item.reply}}}
				result := fake.client().Send(context.Background(), tc.config, Target{Kind: TargetGroup, ID: "group-1"}, testMessage, "alert-1")
				if result.Status != item.status || result.Reason.Key != item.reason {
					t.Fatalf("got %s %q, want %s %q", result.Status, result.Reason.Key, item.status, item.reason)
				}
				for _, secret := range []string{tc.config.App.Secret, "t-1", "fixture"} {
					for _, value := range result.Reason.Params {
						if text, ok := value.(string); ok && strings.Contains(text, secret) {
							t.Fatalf("reason leaks %q", secret)
						}
					}
				}
			})
		}
	}
}

func TestExpiredTokenIsRenewedOnce(t *testing.T) {
	expired := map[string]reply{
		Feishu: {code: 400, body: `{"code":99991663}`}, Lark: {code: 401, body: `{"code":99991663}`},
		WeCom: {code: 200, body: `{"errcode":42001}`}, DingTalk: {code: 400, body: `{"code":"InvalidAuthentication"}`},
	}
	for platform, tc := range appCases() {
		t.Run(platform, func(t *testing.T) {
			fake := &fakePlatform{t: t, replies: map[string][]reply{tc.tokenPath: {{code: 200, body: tc.token}}, tc.sendPath: {expired[platform], {code: 200, body: tc.sent}}}}
			client := fake.client()
			if result := client.Send(context.Background(), tc.config, Target{Kind: TargetGroup, ID: "g"}, testMessage, "k"); result.Status != StatusSent {
				t.Fatalf("not recovered: %+v", result)
			}
			if fake.count(tc.tokenPath) != 2 || fake.count(tc.sendPath) != 2 {
				t.Fatalf("token requests %d, sends %d", fake.count(tc.tokenPath), fake.count(tc.sendPath))
			}
			// 令牌有效期内不重复获取。
			client.Send(context.Background(), tc.config, Target{Kind: TargetGroup, ID: "g"}, testMessage, "k2")
			if fake.count(tc.tokenPath) != 2 {
				t.Fatal("cached token was not reused")
			}
			// 一直失效时只重取一次，不会循环。
			fake.replies[tc.sendPath] = []reply{expired[platform]}
			if result := client.Send(context.Background(), tc.config, Target{Kind: TargetGroup, ID: "g"}, testMessage, "k3"); result.Status != StatusFailed || result.Reason.Key != "bot.reason_credentials" {
				t.Fatalf("persistent token rejection: %+v", result)
			}
			if fake.count(tc.tokenPath) != 3 {
				t.Fatalf("token requests %d", fake.count(tc.tokenPath))
			}
		})
	}
}

func TestWrongAppSecretIsReported(t *testing.T) {
	for platform, tc := range appCases() {
		t.Run(platform, func(t *testing.T) {
			body := map[string]string{Feishu: `{"code":10014}`, Lark: `{"code":10014}`, WeCom: `{"errcode":40001}`, DingTalk: `{"code":"invalidClientIdOrSecret"}`}[platform]
			code := 200
			if platform == DingTalk {
				code = 400
			}
			fake := &fakePlatform{t: t, replies: map[string][]reply{tc.tokenPath: {{code: code, body: body}}}}
			result := fake.client().Send(context.Background(), tc.config, Target{Kind: TargetGroup, ID: "g"}, testMessage, "k")
			if result.Status != StatusFailed || result.Reason.Key != "bot.reason_credentials" {
				t.Fatalf("%+v", result)
			}
			// 取令牌时平台没有响应：消息确定没有发出，是失败，不是「结果待确认」。
			fake = &fakePlatform{t: t, replies: map[string][]reply{tc.tokenPath: {{lost: true}}}}
			if result = fake.client().Send(context.Background(), tc.config, Target{Kind: TargetGroup, ID: "g"}, testMessage, "k"); result.Status != StatusFailed || result.Reason.Key != "bot.reason_platform_unavailable" {
				t.Fatalf("lost token request: %+v", result)
			}
		})
	}
}

func TestPrivateMessagePayloads(t *testing.T) {
	cases := appCases()
	paths := map[string]string{
		Feishu: cases[Feishu].sendPath, WeCom: "qyapi.weixin.qq.com/cgi-bin/message/send", DingTalk: "api.dingtalk.com/v1.0/robot/oToMessages/batchSend",
	}
	for platform, path := range paths {
		tc := cases[platform]
		fake := &fakePlatform{t: t, replies: map[string][]reply{tc.tokenPath: {{code: 200, body: tc.token}}, path: {{code: 200, body: tc.sent}}}}
		message := testMessage
		message.Content = `<a href="https://evil.example">点我</a><@all>`
		if result := fake.client().Send(context.Background(), tc.config, Target{Kind: TargetUser, ID: "user-1"}, message, "alert-1"); result.Status != StatusSent {
			t.Fatalf("%s: %+v", platform, result)
		}
		call := fake.calls[len(fake.calls)-1]
		switch platform {
		case Feishu:
			content, _ := call.body["content"].(string)
			if call.query != "receive_id_type=open_id" || call.body["msg_type"] != "post" || call.body["uuid"] != "alert-1" || call.header.Get("Authorization") != "Bearer t-1" || !strings.Contains(content, `"tag":"text"`) {
				t.Fatalf("feishu request: %+v", call)
			}
		case WeCom:
			text, _ := call.body["text"].(map[string]any)
			content, _ := text["content"].(string)
			if call.body["touser"] != "user-1" || call.body["enable_duplicate_check"] != float64(1) || strings.Contains(content, "<") || !strings.Contains(content, "＜a href") {
				t.Fatalf("wecom request: %+v", call.body)
			}
		case DingTalk:
			if call.header.Get("x-acs-dingtalk-access-token") != "t-1" || call.body["msgKey"] != "sampleText" || call.body["robotCode"] != "dingkey123" {
				t.Fatalf("dingtalk request: %+v", call.body)
			}
		}
	}
}

// 平台返回成功、但说明接收人无效或被限流时，不能当成已发送。
func TestPartialRejectionsAreNotSuccess(t *testing.T) {
	cases := appCases()
	for name, tc := range map[string]struct {
		platform, path, body, status, reason string
		invalid                              bool
	}{
		"wecom invalid user":    {WeCom, "qyapi.weixin.qq.com/cgi-bin/message/send", `{"errcode":0,"invaliduser":"user-1"}`, StatusFailed, "bot.reason_user_unavailable", true},
		"wecom unlicensed user": {WeCom, "qyapi.weixin.qq.com/cgi-bin/message/send", `{"errcode":0,"unlicenseduser":"user-1"}`, StatusFailed, "bot.reason_user_unavailable", true},
		"dingtalk invalid user": {DingTalk, "api.dingtalk.com/v1.0/robot/oToMessages/batchSend", `{"processQueryKey":"k","invalidStaffIdList":["user-1"]}`, StatusFailed, "bot.reason_user_unavailable", true},
		"dingtalk limited user": {DingTalk, "api.dingtalk.com/v1.0/robot/oToMessages/batchSend", `{"processQueryKey":"k","flowControlledStaffIdList":["user-1"]}`, StatusRetry, "bot.reason_rate_limited", false},
	} {
		t.Run(name, func(t *testing.T) {
			app := cases[tc.platform]
			fake := &fakePlatform{t: t, replies: map[string][]reply{app.tokenPath: {{code: 200, body: app.token}}, tc.path: {{code: 200, body: tc.body}}}}
			result := fake.client().Send(context.Background(), app.config, Target{Kind: TargetUser, ID: "user-1"}, testMessage, "k")
			if result.Status != tc.status || result.Reason.Key != tc.reason || result.InvalidUser != tc.invalid {
				t.Fatalf("%+v", result)
			}
		})
	}
}

func TestWebhookMessages(t *testing.T) {
	for platform, tc := range map[string]struct {
		url, path, ok, rejected, reason string
	}{
		Feishu:   {"https://open.feishu.cn/open-apis/bot/v2/hook/fixture", "open.feishu.cn/open-apis/bot/v2/hook/fixture", `{"code":0}`, `{"code":19021}`, "bot.reason_webhook_security"},
		Lark:     {"https://open.larksuite.com/open-apis/bot/v2/hook/fixture", "open.larksuite.com/open-apis/bot/v2/hook/fixture", `{"code":0}`, `{"code":19024}`, "bot.reason_webhook_security"},
		WeCom:    {"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=fixture", "qyapi.weixin.qq.com/cgi-bin/webhook/send", `{"errcode":0}`, `{"errcode":93000}`, "bot.reason_webhook_invalid"},
		DingTalk: {"https://oapi.dingtalk.com/robot/send?access_token=fixture", "oapi.dingtalk.com/robot/send", `{"errcode":0}`, `{"errcode":310000}`, "bot.reason_webhook_security"},
	} {
		t.Run(platform, func(t *testing.T) {
			config := Config{Platform: platform, Webhook: WebhookConfig{Enabled: true, URL: tc.url, Secret: "sign"}}
			fake := &fakePlatform{t: t, replies: map[string][]reply{tc.path: {{code: 200, body: tc.ok}, {code: 200, body: tc.rejected}, {code: 200, body: `{}`}}}}
			client := fake.client()
			if result := client.Send(context.Background(), config, Target{Kind: TargetWebhook}, testMessage, "k"); result.Status != StatusSent {
				t.Fatalf("%+v", result)
			}
			call := fake.calls[0]
			if (platform == Feishu || platform == Lark) && (call.body["sign"] == nil || call.body["timestamp"] != "1700000000") {
				t.Fatalf("missing signature: %+v", call.body)
			}
			if platform == DingTalk && (!strings.Contains(call.query, "sign=") || !strings.Contains(call.query, "timestamp=1700000000000")) {
				t.Fatalf("missing signature: %s", call.query)
			}
			if result := client.Send(context.Background(), config, Target{Kind: TargetWebhook}, testMessage, "k"); result.Status != StatusFailed || result.Reason.Key != tc.reason {
				t.Fatalf("%+v", result)
			}
			// 200 但没有成功标志：不能当成已发送。
			if result := client.Send(context.Background(), config, Target{Kind: TargetWebhook}, testMessage, "k"); result.Status != StatusUnknown {
				t.Fatalf("%+v", result)
			}
		})
	}
}

func TestTelegramGroupMessages(t *testing.T) {
	config := Config{Platform: Telegram, App: AppConfig{Enabled: true, Secret: "123456:fake_token"}}
	path := "api.telegram.org/bot123456:fake_token/sendMessage"
	for _, item := range []struct {
		reply          reply
		status, reason string
		after          time.Duration
	}{
		{reply{code: 200, body: `{"ok":true,"result":{"message_id":1}}`}, StatusSent, "", 0},
		{reply{code: 401, body: `{"ok":false,"error_code":401}`}, StatusFailed, "bot.reason_credentials", 0},
		{reply{code: 403, body: `{"ok":false,"error_code":403}`}, StatusFailed, "bot.reason_not_in_group", 0},
		{reply{code: 429, body: `{"ok":false,"error_code":429,"parameters":{"retry_after":35}}`}, StatusRetry, "bot.reason_rate_limited", 35 * time.Second},
		{reply{code: 200, body: `{"ok":true}`}, StatusUnknown, "bot.reason_unconfirmed", 0},
	} {
		fake := &fakePlatform{t: t, replies: map[string][]reply{path: {item.reply}}}
		result := fake.client().Send(context.Background(), config, Target{Kind: TargetGroup, ID: "-1001"}, testMessage, "k")
		if result.Status != item.status || result.Reason.Key != item.reason || result.RetryAfter != item.after {
			t.Fatalf("%s: %+v", item.reply.body, result)
		}
	}
}

func TestListGroupsFollowsPages(t *testing.T) {
	tc := appCases()[Feishu]
	path := "open.feishu.cn/open-apis/im/v1/chats"
	fake := &fakePlatform{t: t, replies: map[string][]reply{tc.tokenPath: {{code: 200, body: tc.token}}, path: {
		{code: 200, body: `{"code":0,"data":{"items":[{"chat_id":"oc_1","name":"运维群","chat_status":"normal"},{"chat_id":"oc_x","name":"旧群","chat_status":"dissolved"}],"has_more":true,"page_token":"p2"}}`},
		{code: 200, body: `{"code":0,"data":{"items":[{"chat_id":"oc_2","name":"值班群"}],"has_more":false}}`},
	}}}
	groups, err := fake.client().ListGroups(context.Background(), tc.config)
	if err != nil || len(groups) != 2 || groups[0].Name != "运维群" || groups[1].ID != "oc_2" {
		t.Fatalf("%+v %v", groups, err)
	}
}

func TestFindUser(t *testing.T) {
	cases := appCases()
	for name, tc := range map[string]struct {
		platform     string
		replies      map[string][]reply
		phone, email string
		id           string
		err          error
		misses       int
	}{
		"feishu by phone": {Feishu, map[string][]reply{"open.feishu.cn/open-apis/contact/v3/users/batch_get_id": {{code: 200, body: `{"code":0,"data":{"user_list":[{"mobile":"13800138000","user_id":"ou_1"},{"email":"a@b.c"}]}}`}}}, "138-0013-8000", "a@b.c", "ou_1", nil, 0},
		"feishu missing":  {Feishu, map[string][]reply{"open.feishu.cn/open-apis/contact/v3/users/batch_get_id": {{code: 200, body: `{"code":0,"data":{"user_list":[{"mobile":"13800138000"}]}}`}}}, "13800138000", "", "", ErrUserNotFound, 1},
		"wecom falls back to email": {WeCom, map[string][]reply{
			"qyapi.weixin.qq.com/cgi-bin/user/getuserid":           {{code: 200, body: `{"errcode":46004}`}},
			"qyapi.weixin.qq.com/cgi-bin/user/get_userid_by_email": {{code: 200, body: `{"errcode":0,"userid":"zhang"}`}},
		}, "+8613800138000", "z@corp.com", "zhang", nil, 1},
		"wecom missing": {WeCom, map[string][]reply{
			"qyapi.weixin.qq.com/cgi-bin/user/getuserid":           {{code: 200, body: `{"errcode":46004}`}},
			"qyapi.weixin.qq.com/cgi-bin/user/get_userid_by_email": {{code: 200, body: `{"errcode":46004}`}},
		}, "13800138000", "z@corp.com", "", ErrUserNotFound, 2},
		"dingtalk by phone": {DingTalk, map[string][]reply{"oapi.dingtalk.com/topapi/v2/user/getbymobile": {{code: 200, body: `{"errcode":0,"result":{"userid":"m1"}}`}}}, "13800138000", "", "m1", nil, 0},
		"dingtalk missing":  {DingTalk, map[string][]reply{"oapi.dingtalk.com/topapi/v2/user/getbymobile": {{code: 200, body: `{"errcode":60121}`}}}, "13800138000", "", "", ErrUserNotFound, 1},
		"no contact":        {DingTalk, map[string][]reply{}, "", "a@b.c", "", ErrUserNotFound, 0},
	} {
		t.Run(name, func(t *testing.T) {
			app := cases[tc.platform]
			tc.replies[app.tokenPath] = []reply{{code: 200, body: app.token}}
			fake := &fakePlatform{t: t, replies: tc.replies}
			id, misses, err := fake.client().FindUser(context.Background(), app.config, tc.phone, tc.email)
			if id != tc.id || !errors.Is(err, tc.err) || misses != tc.misses {
				t.Fatalf("got %q misses=%d err=%v", id, misses, err)
			}
		})
	}
}

// 平台暂时不可用时不能当成「查无此人」记下来。
func TestFindUserOutageIsNotNotFound(t *testing.T) {
	app := appCases()[WeCom]
	fake := &fakePlatform{t: t, replies: map[string][]reply{app.tokenPath: {{code: 200, body: app.token}}, "qyapi.weixin.qq.com/cgi-bin/user/getuserid": {{code: 503, body: ``}}}}
	if _, _, err := fake.client().FindUser(context.Background(), app.config, "13800138000", "a@b.c"); err == nil || errors.Is(err, ErrUserNotFound) {
		t.Fatalf("outage reported as %v", err)
	}
}
