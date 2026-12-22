package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/alertbot"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 任务告警规则选了告警机器人：任务失败时每个目的地各一条事件；改规则去掉一个群，只取消发往那个群的事件。
func TestJobAlertsReachBotsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		config := func(groups ...botplatform.Group) botplatform.Config {
			return botplatform.Config{Platform: botplatform.Feishu, App: botplatform.AppConfig{Enabled: true, AppID: "cli_a", Secret: "s", Groups: groups}}
		}
		first, err := alertbot.Create(ctx, alertbot.Input{Name: fmt.Sprintf("甲 %d", f.User), Status: consts.StatusEnabled, Config: config(botplatform.Group{ID: "oc_1", Name: "一"}, botplatform.Group{ID: "oc_2", Name: "二"})})
		if err != nil {
			return err
		}
		second, err := alertbot.Create(ctx, alertbot.Input{Name: fmt.Sprintf("乙 %d", f.User), Status: consts.StatusEnabled, Config: config(botplatform.Group{ID: "oc_3", Name: "三"})})
		if err != nil {
			return err
		}
		svc := Default()
		input := jobmodel.AlertRuleCreateInput{Name: fmt.Sprintf("失败告警 %d", f.User), EventTypes: []string{"failed"}, Channel: "bot", CooldownSeconds: 60, Enabled: true,
			AlertRuleBots: jobmodel.AlertRuleBots{BotIds: []int64{first, second}}}
		ruleID, err := svc.AlertRuleCreate(ctx, input)
		if err != nil {
			return err
		}
		execution := entity.JobExecution{Id: snowflake.GenID(), JobId: snowflake.GenID(), JobName: "夜间任务"}
		if err = createAlertEvents(ctx, tx, consts.DefaultTenantId, execution, "failed", time.Now()); err != nil {
			return err
		}
		events := dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, RuleId: ruleID})
		var rows []entity.JobAlertEvent
		if err = events.Clone().Order("id").Scan(&rows); err != nil {
			return err
		}
		if len(rows) != 3 || rows[0].Payload.Get("receiverName").String() == "" {
			return fmt.Errorf("%d events %+v", len(rows), rows)
		}
		input.BotIds = []int64{first}
		if _, err = svc.AlertRuleUpdate(ctx, jobmodel.AlertRuleUpdateInput{Id: ruleID, AlertRuleCreateInput: input}); err != nil {
			return err
		}
		for status, want := range map[string]int{"queued": 2, "cancelled": 1} {
			if count, err := events.Clone().Where("status", status).Count(); err != nil || count != want {
				return fmt.Errorf("%s events %d, want %d (%v)", status, count, want, err)
			}
		}
		return nil
	})
}

func TestBotRateLimitDoesNotUseUpAlertRetries(t *testing.T) {
	now, config := time.Now(), alertRuntimeConfig{MaxAttempts: 3, BaseRetrySeconds: 10, MaxRetrySeconds: 60}
	at := now.Add(time.Minute)
	if state := nextAlertDeliveryState(2, &alertbot.Postponed{At: at}, now, config); state.Status != alertStatusQueued || state.RetryCount != 2 || !state.ScheduledAt.Equal(at) || state.Terminal {
		t.Fatalf("%+v", state)
	}
	reason := i18n.M("alert_bot.rate_limit_expired", i18n.Params{"minutes": 15})
	if state := nextAlertDeliveryState(0, &alertbot.Cancelled{Reason: reason}, now, config); state.Status != alertStatusCancelled || state.ErrorMessage.Key != reason.Key || !state.Terminal {
		t.Fatalf("%+v", state)
	}
}

func TestJobWebhookRejectsGroupBotAddress(t *testing.T) {
	_, _, err := normalizeAlertTargets("webhook", []string{"https://open.feishu.cn/open-apis/bot/v2/hook/x"})
	if err := bizfixture.ExpectClientError(err, "alert_bot.webhook_is_group_bot"); err != nil {
		t.Fatal(err)
	}
}
