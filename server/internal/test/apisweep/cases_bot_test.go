package apisweep

import (
	"context"
	"fmt"

	"vogo/internal/library/botplatform"
	"vogo/internal/service/bot"
)

// 机器人接口：平台接口换成假的（不连外网），表单、权限、存库、排队都走真实代码。

type sweepBotPlatform struct{}

func (sweepBotPlatform) Send(context.Context, botplatform.Config, botplatform.Target, botplatform.Message, string) botplatform.Result {
	return botplatform.Result{Status: botplatform.StatusSent}
}
func (sweepBotPlatform) Check(context.Context, botplatform.Config) error { return nil }
func (sweepBotPlatform) ListGroups(context.Context, botplatform.Config) ([]botplatform.Group, error) {
	return []botplatform.Group{{ID: "oc_sweep", Name: "巡检群"}}, nil
}
func (sweepBotPlatform) CreateGroup(_ context.Context, _ botplatform.Config, name string, _ []string) (botplatform.Group, error) {
	return botplatform.Group{ID: "chat_sweep", Name: name}, nil
}
func (sweepBotPlatform) FindUser(_ context.Context, _ botplatform.Config, phone, email string) (string, int, error) {
	return "user-" + phone + email, 0, nil
}
func (sweepBotPlatform) WaitForGroupCode(ctx context.Context, _ botplatform.Config, _ string, connected func()) (botplatform.BoundGroup, error) {
	connected()
	<-ctx.Done()
	return botplatform.BoundGroup{}, ctx.Err()
}

const sweepFeishuHook = "https://open.feishu.cn/open-apis/bot/v2/hook/apisweep"

func botFeishuConfig() map[string]any {
	return map[string]any{"platform": "feishu",
		"webhook": map[string]any{"enabled": true, "webhookUrl": sweepFeishuHook, "secret": ""},
		"app": map[string]any{"enabled": true, "appId": "cli_apisweep", "secret": "sweep-app-secret", "identitySourceId": 0,
			"groups": []any{map[string]any{"id": "oc_sweep", "name": "巡检群"}}}}
}

func botAppConfig(platform string) map[string]any {
	app := map[string]any{"enabled": true, "secret": "sweep-app-secret", "identitySourceId": 0, "groups": []any{}}
	switch platform {
	case botplatform.WeCom:
		app["corpId"], app["agentId"] = "ww12345678", "1000002"
	case botplatform.DingTalk:
		app["appId"], app["robotCode"] = "dingsweep", "dingsweep"
	}
	return map[string]any{"platform": platform, "webhook": map[string]any{"enabled": false, "webhookUrl": "", "secret": ""}, "app": app}
}

func botTarget(config map[string]any) map[string]any {
	return map[string]any{"owner": "alert", "configId": 0, "config": config}
}

func botAlertBody() map[string]any {
	return map[string]any{"name": fmt.Sprintf("巡检告警机器人%d", bizSeq()), "status": bizStatusEnabled, "remark": "", "config": botFeishuConfig()}
}

func newAlertBot(c *caseCtx) string {
	res := c.call("POST /admin/alert/bot/create", c.env().tenant, request{body: botAlertBody()})
	return bizText(bizDataOf(res)["id"])
}

func startBotBind(c *caseCtx) string {
	res := c.call("POST /admin/bot/config/bind-group", c.env().tenant, request{body: botTarget(botAppConfig(botplatform.DingTalk))})
	return bizText(bizDataOf(res)["id"])
}

// failedBotMessage 直接写一条失败的发送队列记录：真实的失败要等后台重试 5 次。
func failedBotMessage(c *caseCtx) string {
	id := fmt.Sprintf("%d", 7_000_000_000+int64(bizSeq()))
	return c.value(`INSERT INTO shared.bot_message (id,tenant_id,source_kind,source_key,config_owner,config_id,platform,target_kind,target_key,title,payload,status,attempts)
		VALUES ($1::bigint,$2,'flow',$1,'flow',1,'feishu','user','user:sweep','巡检','{}','failed',5) RETURNING id`, id, testTenant)
}

func init() {
	bot.UseClientForTest(sweepBotPlatform{})
	toolCase := func(config func() map[string]any) caseFunc {
		return func(_ *caseCtx, req *request) { req.body = botTarget(config()) }
	}
	registerCases(map[string]caseFunc{
		"POST /admin/bot/config/check":         toolCase(botFeishuConfig),
		"POST /admin/bot/config/groups":        toolCase(botFeishuConfig),
		"POST /admin/bot/config/test":          toolCase(botFeishuConfig),
		"POST /admin/bot/config/reset-lookups": toolCase(botFeishuConfig),
		"POST /admin/bot/config/bind-group":    toolCase(func() map[string]any { return botAppConfig(botplatform.DingTalk) }),
		"POST /admin/bot/config/create-group": func(c *caseCtx, req *request) {
			second, _ := bizNewUserWithoutEmail(c)
			req.body = botTarget(botAppConfig(botplatform.WeCom))
			req.body["name"], req.body["userIds"] = "巡检群", []any{bizTenantAdminText, second}
		},
		"GET /admin/bot/config/bind-status": func(c *caseCtx, req *request) { req.query = map[string]any{"id": startBotBind(c)} },
		"POST /admin/bot/config/cancel-bind": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": startBotBind(c)}
		},
		"POST /admin/bot/message/retry": func(c *caseCtx, req *request) { req.body = map[string]any{"ids": []any{failedBotMessage(c)}} },
		"POST /admin/alert/bot/create":  func(_ *caseCtx, req *request) { req.body = botAlertBody() },
		"POST /admin/alert/bot/update": func(c *caseCtx, req *request) {
			req.body = botAlertBody()
			req.body["id"] = newAlertBot(c)
		},
		"POST /admin/alert/bot/status": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{newAlertBot(c)}, "status": bizStatusDisabled}
		},
		"POST /admin/alert/bot/delete": func(c *caseCtx, req *request) { req.body = map[string]any{"ids": []any{newAlertBot(c)}} },
		"POST /admin/flow-center/bot/update": func(_ *caseCtx, req *request) {
			req.body = map[string]any{"status": bizStatusEnabled, "config": botFeishuConfig()}
		},
		"POST /admin/notification-center/channels/update-bot": func(_ *caseCtx, req *request) {
			req.body = map[string]any{"status": bizStatusEnabled, "config": botFeishuConfig()}
		},
	})
}
