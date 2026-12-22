package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/bot"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

// feishuBothWays 同时配了群机器人地址和机器人应用（两个群、私信给接收人）。
func feishuBothWays() botplatform.Config {
	return botplatform.Config{Platform: botplatform.Feishu,
		Webhook: botplatform.WebhookConfig{Enabled: true, URL: "https://open.feishu.cn/open-apis/bot/v2/hook/fixture-key", Secret: "signing-secret"},
		App: botplatform.AppConfig{Enabled: true, AppID: "cli_fixture", Secret: "app-fixture-secret", PrivateMessage: true,
			Groups: []botplatform.Group{{ID: "oc_1", Name: "运维群"}, {ID: "oc_2", Name: "值班群"}}}}
}

func noticeFor(title string, channels []string, users ...int64) *model.NoticeCreateInput {
	return &model.NoticeCreateInput{Title: title, Content: "通知正文", Type: 1, Status: 1, TargetType: "users", TargetIds: users,
		DeliverySettings: &model.NoticeDeliverySettings{Channels: channels}}
}

// 两种都配了就都发，只配一种就发那一种；每个目的地一条，重新保存公告不重复，停用公告取消未发的。
func TestBotChannelsSendToEverythingConfiguredPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		svc := NewNotificationCenterService()
		if err := svc.UpdateBotChannel(ctx, 1, feishuBothWays()); err != nil {
			return err
		}
		if err := svc.UpdateBotChannel(ctx, 1, botplatform.Config{Platform: botplatform.WeCom,
			Webhook: botplatform.WebhookConfig{Enabled: true, URL: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=fixture-key"}}); err != nil {
			return err
		}
		items, err := svc.Channels(ctx)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(items)
		for _, secret := range []string{"fixture-key", "signing-secret", "app-fixture-secret"} {
			if strings.Contains(string(raw), secret) {
				return fmt.Errorf("channel list disclosed a secret")
			}
		}
		options, err := svc.ChannelOptions(ctx)
		if err != nil {
			return err
		}
		for _, option := range options {
			if option.Channel == botplatform.Feishu && (len(option.Targets) != 3 || !option.PrivateMessage || option.Status != 1) {
				return fmt.Errorf("publisher sees %+v", option)
			}
		}
		title := fmt.Sprintf("bot-destinations-%d", f.User)
		in := noticeFor(title, []string{"inbox", "feishu", "wecom"}, f.Actor, f.User)
		if err := NewNoticeService().Create(ctx, in); err != nil {
			return err
		}
		id, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, Title: title}).Fields("id").Value()
		if err != nil {
			return err
		}
		q := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, NoticeId: id.Int64()})
		var rows []entity.NotificationDelivery
		if err := q.Clone().Scan(&rows); err != nil {
			return err
		}
		kinds := map[string]int{}
		for _, row := range rows {
			kind, _, _ := strings.Cut(row.TargetKey, ":")
			kinds[row.Channel+" "+kind]++
			if (kind == "user") != (row.UserId != 0) || row.Status != "queued" {
				return fmt.Errorf("invalid delivery %+v", row)
			}
			if err := validateNotificationDeliveryParentTx(ctx, tx, row); err != nil {
				return err
			}
		}
		if len(rows) != 6 || kinds["feishu webhook"] != 1 || kinds["feishu group"] != 2 || kinds["feishu user"] != 2 || kinds["wecom webhook"] != 1 {
			return fmt.Errorf("destinations %v", kinds)
		}
		if err := NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id.Int64(), NoticeCreateInput: *in}); err != nil {
			return err
		}
		if n, err := q.Clone().Count(); err != nil || n != 6 {
			return fmt.Errorf("editing sent the notice again: %d %v", n, err)
		}
		if err := NewNoticeService().SetStatus(ctx, []int64{id.Int64()}, 2); err != nil {
			return err
		}
		if n, err := q.Clone().Where("status", "cancelled").Count(); err != nil || n != 6 {
			return fmt.Errorf("deliveries were not cancelled: %d %v", n, err)
		}
		return nil
	})
}

func TestBotChannelWithoutDestinationRejectsPublicationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, f bizfixture.Fixture) error {
		config := feishuBothWays()
		config.Webhook, config.App.Groups, config.App.PrivateMessage = botplatform.WebhookConfig{}, nil, false
		if err := NewNotificationCenterService().UpdateBotChannel(ctx, 1, config); err != nil {
			return err
		}
		err := NewNoticeService().Create(ctx, noticeFor(fmt.Sprintf("bot-nowhere-%d", f.User), []string{"inbox", "feishu"}, f.User))
		return bizfixture.ExpectClientError(err, "notification.bot_target_required")
	})
}

func TestSimulationCoversOnlyChannelsWithoutARealTestPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, f bizfixture.Fixture) error {
		svc := NewNotificationCenterService()
		other := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		if _, _, err := svc.Simulate(other, "webhook", "title", "body", "accepted"); err == nil {
			return fmt.Errorf("unauthorized simulation allowed")
		}
		if _, _, err := svc.Simulate(ctx, "feishu", "title", "body", "accepted"); err == nil {
			return fmt.Errorf("bot channels must use a real test message")
		}
		for _, channel := range []string{"inbox", "email", "sms", "webhook"} {
			for _, scenario := range []struct{ outcome, status string }{{"accepted", "sent"}, {"rejected", "failed"}, {"timeout", "unknown"}} {
				status, request, err := svc.Simulate(ctx, channel, "测试", "内容", scenario.outcome)
				if err != nil {
					return err
				}
				if status != scenario.status || request == "" {
					return fmt.Errorf("invalid simulated %s result", channel)
				}
			}
		}
		return nil
	})
}

// 机器人被限速时放回排队、不占发送次数；失败时把平台给的原因写进记录。
func TestBotDeliveryOutcomes(t *testing.T) {
	row := entity.NotificationDelivery{Attempts: 1}
	limited := deliveryOutcome(row, bot.StatusRetry, &botDeliveryError{result: bot.Result{Status: bot.StatusRetry, Reason: i18n.M("bot.reason_rate_limited"), RetryAfter: time.Minute}})
	if limited.Status != "queued" || limited.Attempts != 0 || time.Until(limited.ScheduledAt.Time) < 50*time.Second {
		t.Fatalf("%+v", limited)
	}
	failed := deliveryOutcome(row, bot.StatusFailed, &botDeliveryError{result: bot.Result{Status: bot.StatusFailed, Reason: i18n.M("bot.reason_rejected", i18n.Params{"code": "230001"})}})
	if failed.Status != "failed" || failed.Error != "bot.reason_rejected" || failed.Attempts != nil || failed.TextParams.Get("code").String() != "230001" {
		t.Fatalf("%+v", failed)
	}
	if lost := deliveryOutcome(row, "", nil); lost.Status != "unknown" || lost.Error != deliveryReasonUnconfirmed {
		t.Fatalf("%+v", lost)
	}
}

func TestNotificationMessageTemplatePermissionsAndPersistencePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		in := model.NotificationMessageTemplateCreateInput{Code: fmt.Sprintf("fixture_%d", f.User), Name: "多渠道通知", Title: "你好 ${name}", Content: "${message}", Channels: []string{"inbox", "lark"}, Status: 1}
		if err := NewNotificationCenterService().CreateMessageTemplate(ctx, in); err != nil {
			return err
		}
		items, total, err := NewNotificationCenterService().MessageTemplates(ctx, in.Code, 1, 1, 20)
		if err != nil {
			return err
		}
		if total != 1 || len(items[0].Variables) != 2 || len(items[0].Channels) != 2 {
			return fmt.Errorf("template did not roundtrip")
		}
		if err := NewNotificationCenterService().CreateMessageTemplate(ctx, in); err == nil {
			return fmt.Errorf("duplicate code accepted")
		}
		updated := model.NotificationMessageTemplateUpdateInput{Id: items[0].Id, NotificationMessageTemplateCreateInput: in}
		updated.Status = 2
		if err := NewNotificationCenterService().UpdateMessageTemplate(ctx, updated); err != nil {
			return err
		}
		_, total, err = NewNotificationCenterService().MessageTemplates(ctx, updated.Code, 1, 1, 20)
		if err != nil {
			return err
		}
		if total != 0 {
			return fmt.Errorf("disabled template returned as active")
		}
		other := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		if err := NewNotificationCenterService().UpdateMessageTemplate(other, updated); err == nil {
			return fmt.Errorf("template permission bypass")
		}
		if _, _, err := NewNotificationCenterService().MessageTemplates(other, "", 0, 1, 20); err == nil {
			return fmt.Errorf("template read permission bypass")
		}

		foreign := fmt.Sprintf("template_%d", f.User)
		if err := pgtest.CreateTenantTx(ctx, tx, foreign); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, foreign); err != nil {
			return err
		}
		if _, err := dao.NotificationMessageTemplate.Ctx(ctx).TX(tx).Data(do.NotificationMessageTemplate{Id: f.User, TenantId: foreign, Code: "foreign", Name: "foreign", Title: "foreign", Content: "foreign", Status: 1}).Insert(); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		// Run the isolation assertion as the application role, even when fixtures use the schema owner.
		if _, err := tx.Exec("SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		count, err := dao.NotificationMessageTemplate.Ctx(ctx).TX(tx).Where("id", f.User).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("RLS leaked another tenant template")
		}
		return nil
	})
}

// 通用 Webhook 的投递失败后，管理员重试：投递回到队列、清掉失败原因，并且仍发往发布时固定下来的地址。
// 发布之后改了渠道配置也不能让重试改投到新地址，否则已经排队的保密通知会被改道。
func TestRetryingAFailedWebhookDeliveryKeepsItsDestinationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "webhook", Status: 1, TargetName: "运维系统", Endpoint: "https://example.com/a", Token: "fixture"}); err != nil {
			return err
		}
		title := fmt.Sprintf("shared-retry-%d", f.User)
		if err := NewNoticeService().Create(ctx, &model.NoticeCreateInput{Title: title, Content: "通知正文", Type: 1, Status: 1, TargetType: "users", TargetIds: []int64{f.User},
			DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"inbox", "webhook"}}}); err != nil {
			return err
		}
		var row entity.NotificationDelivery
		if err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Title: title, Channel: "webhook"}).Scan(&row); err != nil {
			return err
		}
		if err := NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "webhook", Status: 1, TargetName: "新系统", Endpoint: "https://example.com/b", Token: "fixture"}); err != nil {
			return err
		}
		if _, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Id: row.Id}).
			Data(do.NotificationDelivery{Status: "failed", Error: deliveryReasonChannelFailed, Attempts: 1}).Update(); err != nil {
			return err
		}

		if err := NewNotificationCenterService().Retry(ctx, row.Id); err != nil {
			return err
		}

		var retried entity.NotificationDelivery
		if err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Id: row.Id}).Scan(&retried); err != nil {
			return err
		}
		if retried.Status != "queued" || retried.Error != "" {
			return fmt.Errorf("the retried delivery is %s %q, want queued without the old reason", retried.Status, retried.Error)
		}
		plain, err := envelope.DecryptJSONObject(ctx, retried.TenantId, retried.Id, notificationchannel.NotificationPayloadPurpose, retried.Payload.Map())
		if err != nil {
			return err
		}
		var destination model.NotificationChannelInput
		if err := gconv.Scan(plain["webhook"], &destination); err != nil {
			return err
		}
		if destination.Endpoint != "https://example.com/a" {
			return fmt.Errorf("the retry redirected the delivery to %q, want the published address", destination.Endpoint)
		}
		return nil
	})
}
