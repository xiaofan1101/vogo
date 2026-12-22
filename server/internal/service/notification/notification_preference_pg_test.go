package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	smsservice "vogo/internal/service/sms"
	"vogo/internal/test/bizfixture"
)

// 接收人关了「系统消息」：公告发给本人的邮件、短信和机器人私信在领取时取消并写明原因，发到群和 Webhook 的照发，
// 站内信照样收到；开着或从没设置过时全部照发。修复前公告不读这个开关，关了照样收到邮件短信。
func TestAnnouncementDeliveryFollowsTheSystemMessageSwitchPostgres(t *testing.T) {
	for _, tc := range []struct {
		name         string
		preferences  *gjson.Json
		wantPersonal string
		wantReason   string
	}{
		{"on", gjson.New(map[string]bool{"systemMessage": true, "accountSecurity": false, "todoTask": false}), "sending", ""},
		{"never set", gjson.New(map[string]bool{}), "sending", ""},
		{"off", gjson.New(map[string]bool{"systemMessage": false}), "cancelled", deliveryReasonRecipientOptedOut},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				if err := enableEveryAnnouncementChannel(ctx); err != nil {
					return err
				}
				templateID, err := smsservice.New().TemplateCreate(ctx, &model.SmsTemplateCreateInput{Code: fmt.Sprintf("preference_%d", f.User), Name: "通知", Content: "固定内容", Signature: "测试", Status: 1})
				if err != nil {
					return err
				}
				if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).
					Data(do.AdminUser{Email: "reader@example.invalid", Phone: "13800138000", NotificationPreferences: tc.preferences}).Update(); err != nil {
					return err
				}
				notice := noticeFor(fmt.Sprintf("preference-%d", f.User), []string{"inbox", "email", "sms", "feishu", "webhook"}, f.User)
				notice.DeliverySettings.SMSTemplateId = templateID
				if err := NewNoticeService().Create(ctx, notice); err != nil {
					return err
				}

				for {
					row, err := claimNotificationDeliveryTx(ctx, tx, consts.DefaultTenantId)
					if err != nil {
						return err
					}
					if row.Id == 0 {
						break
					}
				}

				var rows []entity.NotificationDelivery
				if err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Title: notice.Title}).Scan(&rows); err != nil {
					return err
				}
				personal, shared := 0, 0
				for _, row := range rows {
					wantStatus, wantReason := "sending", ""
					if row.UserId != 0 {
						personal++
						wantStatus, wantReason = tc.wantPersonal, tc.wantReason
					} else {
						shared++
					}
					if row.Status != wantStatus || row.Error != wantReason {
						return fmt.Errorf("%s %s delivery = %s %q, want %s %q", row.Channel, row.TargetKey, row.Status, row.Error, wantStatus, wantReason)
					}
				}
				// 本人：邮件、短信、飞书私信；共用：飞书群机器人地址、两个群、Webhook。
				if personal != 3 || shared != 4 {
					return fmt.Errorf("claimed %d personal and %d shared deliveries, want 3 and 4", personal, shared)
				}
				inbox, err := NewNoticeService().InboxList(bizctx.WithValues(ctx, bizctx.Values{UserID: f.User}), model.NoticeInboxListInput{Page: 1, PageSize: 10})
				if err != nil {
					return err
				}
				if inbox.Total != 1 || inbox.Items[0].Title != notice.Title {
					return fmt.Errorf("the inbox message must always be kept, got %d", inbox.Total)
				}
				return nil
			})
		})
	}
}

func enableEveryAnnouncementChannel(ctx context.Context) error {
	svc := NewNotificationCenterService()
	for _, channel := range []model.NotificationChannelInput{
		{Channel: "email", Status: 1, Host: "smtp.example.invalid", Port: 587, From: "notice@example.invalid", TLSMode: "starttls"},
		{Channel: "sms", Status: 1, Provider: "http", Endpoint: "https://sms.example.invalid/send", Token: "test-channel-token"},
		{Channel: "webhook", Status: 1, Endpoint: "https://hook.example.invalid/notice", TargetName: "业务系统"},
	} {
		if err := svc.UpdateChannel(ctx, channel); err != nil {
			return err
		}
	}
	return svc.UpdateBotChannel(ctx, 1, feishuBothWays())
}
