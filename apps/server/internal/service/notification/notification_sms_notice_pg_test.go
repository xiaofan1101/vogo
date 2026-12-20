package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	smsservice "vogo/internal/service/sms"
	"vogo/internal/test/bizfixture"
)

// noticeSMSPhone 是测试里给接收人填的手机号。
const noticeSMSPhone = "13800138000"

// enableNoticeSMSChannel 经后台保存渠道的接口启用一条 HTTP 网关短信渠道；网关地址只用来通过配置校验，测试不会真的发送。
func enableNoticeSMSChannel(ctx context.Context) error {
	return NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "http",
		Endpoint: "https://sms.example.test/send", Token: "fixture-token"})
}

// 发布带短信渠道的公告：发布前要找到启用的短信模板、并用公告填的变量渲染成功，模板停用时拒绝发布；
// 发布后给有手机号的接收人排一条短信投递（号码打码显示），没有手机号的接收人记一条「缺少地址」的失败投递，
// 管理员能在投递记录里看到谁没收到、为什么。
func TestNoticeWithSMSChannelChecksTheTemplateAndQueuesByPhonePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := enableNoticeSMSChannel(ctx); err != nil {
			return err
		}
		template := &model.SmsTemplateCreateInput{Code: fmt.Sprintf("notice_%d", f.User), Name: "公告短信", Content: "{{name}} 您好，有一条新公告", Signature: "测试", Status: 2}
		templateID, err := smsservice.New().TemplateCreate(ctx, template)
		if err != nil {
			return err
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Data(do.AdminUser{Phone: noticeSMSPhone}).Update(); err != nil {
			return err
		}
		title := fmt.Sprintf("sms-notice-%d", f.User)
		notice := &model.NoticeCreateInput{Title: title, Content: "通知正文", Type: 1, Status: 1, TargetType: "users", TargetIds: []int64{f.Actor, f.User},
			DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"inbox", "sms"}, SMSTemplateId: templateID, SMSVariables: map[string]string{"name": "张三"}}}

		if message, _ := inputerror.Message(NewNoticeService().Create(ctx, notice)); message.Key != "notification.sms_template_required" {
			return fmt.Errorf("publishing with a disabled SMS template got %q, want notification.sms_template_required", message.Key)
		}
		template.Status = 1
		if _, err = smsservice.New().TemplateUpdate(ctx, &model.SmsTemplateUpdateInput{Id: templateID, SmsTemplateCreateInput: *template}); err != nil {
			return err
		}
		if err = NewNoticeService().Create(ctx, notice); err != nil {
			return err
		}

		var rows []entity.NotificationDelivery
		if err = dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Title: title, Channel: "sms"}).Scan(&rows); err != nil {
			return err
		}
		byUser := map[int64]entity.NotificationDelivery{}
		for _, row := range rows {
			byUser[row.UserId] = row
		}
		if len(rows) != 2 {
			return fmt.Errorf("the notice queued %d SMS deliveries, want one per recipient", len(rows))
		}
		if withPhone := byUser[f.User]; withPhone.Status != "queued" || withPhone.ReceiverMasked != smsservice.MaskSMSPhone(noticeSMSPhone) {
			return fmt.Errorf("the recipient with a phone got %s to %q, want a queued SMS to the masked number", withPhone.Status, withPhone.ReceiverMasked)
		}
		if withoutPhone := byUser[f.Actor]; withoutPhone.Status != "failed" || withoutPhone.Error != deliveryReasonAddressMissing {
			return fmt.Errorf("the recipient without a phone got %s %q, want failed with %s", withoutPhone.Status, withoutPhone.Error, deliveryReasonAddressMissing)
		}
		return nil
	})
}
