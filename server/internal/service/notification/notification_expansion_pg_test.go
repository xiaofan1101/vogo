package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

func TestNotificationSharedChannelPublicationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		for _, channel := range []string{"telegram", "lark", "wecom", "dingtalk", "webhook"} {
			config := model.NotificationChannelInput{Channel: channel, Status: 1, TargetName: "运维组", Token: "123456:fixture_token", ChatID: "-100123", Secret: "signing-secret"}
			config.Endpoint = map[string]string{"lark": "https://open.feishu.cn/open-apis/bot/v2/hook/fixture-key", "wecom": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=fixture-key", "dingtalk": "https://oapi.dingtalk.com/robot/send?access_token=fixture-key", "webhook": "https://example.invalid/fixture-key"}[channel]
			if err := NewNotificationCenterService().UpdateChannel(ctx, config); err != nil {
				return err
			}
		}
		items, err := NewNotificationCenterService().Channels(ctx)
		if err != nil {
			return err
		}
		if len(items) != 8 {
			return fmt.Errorf("expected eight channels, got %d", len(items))
		}
		raw, _ := json.Marshal(items)
		for _, secret := range []string{"fixture_token", "fixture-key", "signing-secret"} {
			if strings.Contains(string(raw), secret) {
				return fmt.Errorf("channel list disclosed a secret")
			}
		}
		title := fmt.Sprintf("shared-destination-%d", f.User)
		in := &model.NoticeCreateInput{Title: title, Content: "通知正文", Type: 1, Status: 1, TargetType: "users", TargetIds: []int64{f.Actor, f.User}, DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"inbox", "telegram", "lark", "wecom", "dingtalk", "webhook"}}}
		if err := NewNoticeService().Create(ctx, in); err != nil {
			return err
		}
		id, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, Title: title}).Fields("id").Value()
		if err != nil {
			return err
		}
		updated := &model.NoticeUpdateInput{Id: id.Int64(), NoticeCreateInput: *in}
		var rows []entity.NotificationDelivery
		q := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, NoticeId: updated.Id})
		if err := q.Scan(&rows); err != nil {
			return err
		}
		if len(rows) != 5 {
			return fmt.Errorf("group destinations duplicated per user: %d", len(rows))
		}
		for _, row := range rows {
			if row.UserId != 0 || row.Status != "queued" {
				return fmt.Errorf("invalid shared destination row")
			}
			if err := validateNotificationDeliveryParentTx(ctx, tx, row); err != nil {
				return err
			}
		}
		if err := NewNoticeService().Update(ctx, updated); err != nil {
			return err
		}
		n, err := q.Clone().Count()
		if err != nil {
			return err
		}
		if n != 5 {
			return fmt.Errorf("edit republished group notification")
		}
		// Changing configuration never redirects already queued payloads.
		if err := NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "telegram", Status: 1, TargetName: "new group", ChatID: "-999"}); err != nil {
			return err
		}
		for _, row := range rows {
			if row.Channel != "telegram" {
				continue
			}
			plain, err := envelope.DecryptJSONObject(ctx, row.TenantId, row.Id, notificationchannel.NotificationPayloadPurpose, row.Payload.Map())
			if err != nil {
				return err
			}
			var snapshot model.NotificationChannelInput
			if err := gconv.Scan(plain["botConfig"], &snapshot); err != nil {
				return err
			}
			if snapshot.ChatID != "-100123" {
				return fmt.Errorf("destination snapshot changed")
			}
		}
		other := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		if _, _, err := NewNotificationCenterService().Simulate(other, "telegram", "title", "body", "accepted"); err == nil {
			return fmt.Errorf("unauthorized simulation allowed")
		}
		for _, channel := range []string{"inbox", "email", "sms", "telegram", "lark", "wecom", "dingtalk", "webhook"} {
			for _, scenario := range []struct{ outcome, status string }{{"accepted", "sent"}, {"rejected", "failed"}, {"timeout", "unknown"}} {
				status, request, err := NewNotificationCenterService().Simulate(ctx, channel, "测试", "内容", scenario.outcome)
				if err != nil {
					return err
				}
				if status != scenario.status || request == "" {
					return fmt.Errorf("invalid simulated %s result", channel)
				}
			}
		}
		if err := NewNoticeService().SetStatus(ctx, []int64{updated.Id}, 2); err != nil {
			return err
		}
		n, err = q.Clone().Where("status", "cancelled").Count()
		if err != nil {
			return err
		}
		if n != 5 {
			return fmt.Errorf("shared deliveries not cancelled")
		}
		return nil
	})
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

// 群机器人渠道（共享渠道）的投递失败后，管理员重试：投递回到队列、清掉失败原因，并且仍发往发布时固定下来的群。
// 发布之后改了渠道配置也不能让重试改投到新地址，否则已经排队的保密通知会被改道。
func TestRetryingAFailedSharedChannelDeliveryKeepsItsDestinationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "telegram", Status: 1, TargetName: "运维组", Token: "123456:fixture_token", ChatID: "-100123"}); err != nil {
			return err
		}
		title := fmt.Sprintf("shared-retry-%d", f.User)
		if err := NewNoticeService().Create(ctx, &model.NoticeCreateInput{Title: title, Content: "通知正文", Type: 1, Status: 1, TargetType: "users", TargetIds: []int64{f.User},
			DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"inbox", "telegram"}}}); err != nil {
			return err
		}
		var row entity.NotificationDelivery
		if err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Title: title, Channel: "telegram"}).Scan(&row); err != nil {
			return err
		}
		if err := NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "telegram", Status: 1, TargetName: "新群", Token: "123456:fixture_token", ChatID: "-999"}); err != nil {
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
		if err := gconv.Scan(plain["botConfig"], &destination); err != nil {
			return err
		}
		if destination.ChatID != "-100123" {
			return fmt.Errorf("the retry redirected the delivery to chat %q, want the published chat -100123", destination.ChatID)
		}
		return nil
	})
}
