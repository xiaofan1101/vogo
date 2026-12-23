package monitor

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/alertbot"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 规则选了告警机器人：保存、列表回显、触发时每个目的地各一条投递；限速推迟不占重试次数，目的地移除则取消。
func TestMonitorAlertsReachBotsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		botID, err := alertbot.Create(ctx, alertbot.Input{Name: fmt.Sprintf("运维 %d", f.User), Status: consts.StatusEnabled, Config: botplatform.Config{
			Platform: botplatform.Feishu, Webhook: botplatform.WebhookConfig{Enabled: true, URL: "https://open.feishu.cn/open-apis/bot/v2/hook/x"},
			App: botplatform.AppConfig{Enabled: true, AppID: "cli_a", Secret: "s", Groups: []botplatform.Group{{ID: "oc_1", Name: "运维群"}}}}})
		if err != nil {
			return err
		}
		svc := Default()
		input := &model.MonitorAlertRuleCreateInput{Name: fmt.Sprintf("CPU %d", f.User), Metric: "host.cpu_percent", Comparator: ">=", Threshold: 90,
			WindowMinutes: 5, ConsecutiveHits: 1, CooldownSeconds: 60, Channels: []string{"bot"}, Status: 1}
		if _, err = svc.AlertRuleCreate(ctx, input); bizfixture.ExpectClientError(err, "alert_bot.required") != nil {
			return fmt.Errorf("rule without a bot: %v", err)
		}
		input.BotIds, input.BotUserIds = []int64{botID}, []int64{f.User}
		ruleID, err := svc.AlertRuleCreate(ctx, input)
		if err != nil {
			return err
		}
		list, err := svc.AlertRuleList(ctx, &model.MonitorAlertRuleListInput{Page: 1, PageSize: 10, Name: input.Name})
		if err != nil || len(list.Items) != 1 || len(list.Items[0].BotIds) != 1 || list.Items[0].BotIds[0] != botID || list.Items[0].BotUserIds[0] != f.User {
			return fmt.Errorf("listed %+v %v", list, err)
		}
		var rule entity.MonitorAlertRule
		if err = dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: consts.DefaultTenantId, Id: ruleID}).Scan(&rule); err != nil {
			return err
		}
		incident := entity.MonitorAlertIncident{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, RuleId: ruleID}
		if err = createMonitorAlertDeliveriesTx(ctx, tx, rule, incident.Id, monitorDeliveryFiring); err != nil {
			return err
		}
		deliveries := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: consts.DefaultTenantId, IncidentId: incident.Id})
		var rows []entity.MonitorAlertDelivery
		if err = deliveries.Clone().Order("id").Scan(&rows); err != nil {
			return err
		}
		if len(rows) != 3 {
			return fmt.Errorf("%d deliveries, want the address, the group and the person", len(rows))
		}
		for _, row := range rows {
			if row.Channel != "bot" || row.ReceiverMasked == "" {
				return fmt.Errorf("%+v", row)
			}
		}
		if _, err = deliveries.Clone().Data(do.MonitorAlertDelivery{Status: "sending", RetryCount: 1}).Update(); err != nil {
			return err
		}
		for index, outcome := range []struct {
			err    error
			status string
			retry  int
		}{
			{&alertbot.Postponed{At: time.Now().Add(time.Minute)}, "queued", 1},
			{&alertbot.Cancelled{Reason: i18n.M("bot.reason_target_removed")}, "cancelled", 1},
			{monitorAlertInputError("bot.reason_not_in_group"), "failed", 2},
		} {
			row := rows[index]
			row.RetryCount = 1
			if err = updateMonitorAlertDelivery(ctx, consts.DefaultTenantId, row, outcome.err); err != nil {
				return err
			}
			var stored entity.MonitorAlertDelivery
			if err = dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: consts.DefaultTenantId, Id: row.Id}).Scan(&stored); err != nil {
				return err
			}
			if stored.Status != outcome.status || stored.RetryCount != outcome.retry || (stored.Status == "queued" && !stored.ScheduledAt.After(gtime.Now())) {
				return fmt.Errorf("case %d: %+v", index, stored)
			}
		}
		// 换成别的渠道后清空机器人选择，告警机器人才能删除。
		input.Channels, input.Receivers = []string{"inbox"}, []string{strconv.FormatInt(f.User, 10)}
		if _, err = svc.AlertRuleUpdate(ctx, &model.MonitorAlertRuleUpdateInput{Id: ruleID, MonitorAlertRuleCreateInput: *input}); err != nil {
			return err
		}
		return alertbot.Delete(ctx, []int64{botID})
	})
}

func TestMonitorWebhookRejectsGroupBotAddress(t *testing.T) {
	_, _, err := normalizeMonitorAlertTargets([]string{"webhook"}, []string{"https://oapi.dingtalk.com/robot/send?access_token=x"})
	if err := bizfixture.ExpectClientError(err, "alert_bot.webhook_is_group_bot"); err != nil {
		t.Fatal(err)
	}
}
