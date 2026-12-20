package tenant

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/notification"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationservice "vogo/internal/service/notification"
	"vogo/internal/test/bizfixture"
)

// fakeExpiryReminderSender 记录到期提醒的邮件和短信，代替真实的 SMTP 和短信服务商。
type fakeExpiryReminderSender struct {
	mu        sync.Mutex
	emails    []string
	sms       []model.SmsSendInput
	emailErr  error
	smsTenant []string
}

func installFakeExpiryReminder(t *testing.T, channels expiryReminderChannels, sender *fakeExpiryReminderSender) {
	t.Helper()
	loader, email, sms := expiryReminderChannelLoader, sendExpiryReminderEmail, sendExpiryReminderSMS
	t.Cleanup(func() {
		expiryReminderChannelLoader, sendExpiryReminderEmail, sendExpiryReminderSMS = loader, email, sms
	})
	expiryReminderChannelLoader = func(context.Context) (expiryReminderChannels, error) { return channels, nil }
	sendExpiryReminderEmail = func(_ context.Context, _ notification.SMTPConfig, receiver, _, _ string) error {
		sender.mu.Lock()
		defer sender.mu.Unlock()
		sender.emails = append(sender.emails, receiver)
		return sender.emailErr
	}
	sendExpiryReminderSMS = func(ctx context.Context, input *model.SmsSendInput, _ *model.NotificationChannelInput) (*model.SmsSendOutput, error) {
		sender.mu.Lock()
		defer sender.mu.Unlock()
		sender.sms = append(sender.sms, *input)
		sender.smsTenant = append(sender.smsTenant, bizctx.TenantID(ctx))
		return &model.SmsSendOutput{Status: "sent"}, nil
	}
}

// setExpiryContacts 给夹具里的管理员填邮箱、手机号和通知偏好。
func setExpiryContacts(t *testing.T, ctx context.Context, tenant string, users []int64, contacts []expiryReminderContact) {
	t.Helper()
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for i, contact := range contacts {
			data := do.AdminUser{Email: contact.Email, Phone: contact.Phone}
			if contact.Preferences != nil {
				data.NotificationPreferences = contact.Preferences
			}
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: users[i]}).Data(data).Update(); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func expiringTenantSnapshot(t *testing.T, ctx context.Context, tenant string) expiryReminderTenant {
	t.Helper()
	var row expiryReminderTenant
	if err := pgmodel.Public(ctx, dao.Tenant).Fields("id,name,expire_at").Where(do.Tenant{Id: tenant}).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

func systemInboxTotal(t *testing.T, ctx context.Context, tenant string, user int64) int {
	t.Helper()
	total := 0
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		inbox, err := notificationservice.NewNoticeService().InboxList(bizctx.WithValues(ctx, bizctx.Values{UserID: user}), model.NoticeInboxListInput{Page: 1, PageSize: 10, Category: "system"})
		total = inbox.Total
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return total
}

// 平台渠道已配置：站内信第一次写入的管理员各收到一封邮件和一条短信；关闭「系统消息」偏好的管理员只收站内信；
// 重复执行（重试、并发）不重复发送；短信以平台租户发送，请求标识按到期时间和用户固定。
func TestTenantExpiryReminderSendsEmailAndSMSOncePostgres(t *testing.T) {
	ctx, tenant, users := expiryNotificationFixture(t, true)
	setExpiryContacts(t, ctx, tenant, users[:2], []expiryReminderContact{
		{Email: "admin0@example.com", Phone: "13800138000"},
		{Email: "admin1@example.com", Phone: "13800138001", Preferences: gjson.New(map[string]bool{"systemMessage": false})},
	})
	sender := &fakeExpiryReminderSender{}
	installFakeExpiryReminder(t, expiryReminderChannels{
		Email: &model.NotificationChannelInput{Channel: "email"}, SMS: &model.NotificationChannelInput{Channel: "sms"}, SMSTemplateId: 42,
	}, sender)
	snapshot := expiringTenantSnapshot(t, ctx, tenant)

	for range 2 {
		if _, err := NewTenantCronService().notifyExpiringTenant(context.Background(), snapshot, time.Now(), time.Now().AddDate(0, 0, 7)); err != nil {
			t.Fatal(err)
		}
	}
	for _, user := range users[:2] {
		if got := systemInboxTotal(t, ctx, tenant, user); got != 1 {
			t.Fatalf("user %d must get exactly one inbox reminder, got %d", user, got)
		}
	}
	if len(sender.emails) != 1 || sender.emails[0] != "admin0@example.com" {
		t.Fatalf("only the admin who keeps system messages on gets one email, got %v", sender.emails)
	}
	if len(sender.sms) != 1 {
		t.Fatalf("only one SMS must be sent, got %+v", sender.sms)
	}
	sms := sender.sms[0]
	wantRequest := "sys:tenantexpiry:" + strconv.FormatInt(snapshot.ExpireAt.Time.UTC().Unix(), 10) + ":" + strconv.FormatInt(users[0], 10)
	if sms.Phone != "13800138000" || sms.TemplateId != 42 || sms.RequestId != wantRequest ||
		sms.Variables["tenant_name"] != snapshot.Name || sms.Variables["expire_date"] == "" {
		t.Fatalf("unexpected SMS input %+v (want request %s)", sms, wantRequest)
	}
	if sender.smsTenant[0] != consts.DefaultTenantId {
		t.Fatalf("the SMS must be sent as the platform, got tenant %q", sender.smsTenant[0])
	}
}

// 平台没有配置邮件和短信渠道，或发送失败：站内信照常写入，任务不报错，其他租户不受影响。
func TestTenantExpiryReminderKeepsInboxWithoutChannelsPostgres(t *testing.T) {
	ctx, tenant, users := expiryNotificationFixture(t, true)
	setExpiryContacts(t, ctx, tenant, users[:1], []expiryReminderContact{{Email: "admin0@example.com", Phone: "13800138000"}})

	sender := &fakeExpiryReminderSender{}
	installFakeExpiryReminder(t, expiryReminderChannels{}, sender)
	if err := NewTenantCronService().NotifyExpiring(context.Background()); err != nil {
		t.Fatalf("missing channels must not fail the reminder job: %v", err)
	}
	if got := systemInboxTotal(t, ctx, tenant, users[0]); got != 1 {
		t.Fatalf("the inbox reminder must still be written, got %d", got)
	}
	if len(sender.emails) != 0 || len(sender.sms) != 0 {
		t.Fatalf("nothing may be sent without channels, got emails=%v sms=%v", sender.emails, sender.sms)
	}

	// 真实的渠道读取：测试库里平台没有配置邮件、短信渠道，也应当判为未配置而不是报错。
	channels, err := loadExpiryReminderChannels(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId}))
	if err != nil {
		t.Fatal(err)
	}
	if channels.Email != nil || channels.SMS != nil {
		t.Fatalf("unconfigured platform channels must be skipped, got %+v", channels)
	}
}

func TestTenantExpiryReminderEmailFailureKeepsInboxPostgres(t *testing.T) {
	ctx, tenant, users := expiryNotificationFixture(t, true)
	setExpiryContacts(t, ctx, tenant, users[:1], []expiryReminderContact{{Email: "admin0@example.com"}})
	sender := &fakeExpiryReminderSender{emailErr: errors.New("smtp unavailable")}
	installFakeExpiryReminder(t, expiryReminderChannels{Email: &model.NotificationChannelInput{Channel: "email"}}, sender)
	if _, err := NewTenantCronService().notifyExpiringTenant(context.Background(), expiringTenantSnapshot(t, ctx, tenant), time.Now(), time.Now().AddDate(0, 0, 7)); err != nil {
		t.Fatalf("an email failure must not fail the reminder: %v", err)
	}
	if got := systemInboxTotal(t, ctx, tenant, users[0]); got != 1 {
		t.Fatalf("the inbox reminder must survive the email failure, got %d", got)
	}
	if len(sender.emails) != 1 {
		t.Fatalf("the email must have been attempted once, got %v", sender.emails)
	}
}

// 到期提醒的短信只有平台短信渠道启用、并且到期提醒模板（种子里是停用的，平台填好服务商模板后才启用）也启用时才发：
// 渠道启用但模板停用时跳过短信；模板启用后带上模板编号和渠道配置；渠道停用后又跳过。防的是渠道或模板没准备好时
// 照样去发，每天给每个到期租户的管理员发出必然失败的短信。
func TestTenantExpiryReminderSMSNeedsTheChannelAndTemplatePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		channel := model.NotificationChannelInput{Channel: "sms", Status: consts.StatusEnabled, Provider: "http", Endpoint: "https://sms.example.invalid/send", Token: "test-channel-token"}
		if err := notificationservice.NewNotificationCenterService().UpdateChannel(ctx, channel); err != nil {
			return err
		}
		channels, err := loadExpiryReminderChannels(ctx)
		if err != nil {
			return err
		}
		if channels.SMS != nil {
			return fmt.Errorf("the SMS reminder was enabled while its template is disabled: %+v", channels)
		}
		template, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: consts.DefaultTenantId, Code: TenantExpirySmsTemplateCode}).Value("id")
		if err != nil || template.Int64() == 0 {
			return fmt.Errorf("the seeded expiry reminder template is missing (err=%v)", err)
		}
		if _, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: consts.DefaultTenantId, Id: template.Int64()}).Data(do.SmsTemplate{Status: consts.StatusEnabled}).Update(); err != nil {
			return err
		}
		channels, err = loadExpiryReminderChannels(ctx)
		if err != nil {
			return err
		}
		if channels.SMS == nil || channels.SMSTemplateId != template.Int64() || channels.SMS.Endpoint != channel.Endpoint {
			return fmt.Errorf("the SMS reminder with an enabled channel and template = %+v, want template %d", channels, template.Int64())
		}
		channel.Status = consts.StatusDisabled
		if err := notificationservice.NewNotificationCenterService().UpdateChannel(ctx, channel); err != nil {
			return err
		}
		if channels, err = loadExpiryReminderChannels(ctx); err != nil || channels.SMS != nil {
			return fmt.Errorf("the SMS reminder must be skipped once the channel is disabled, got %+v (err=%v)", channels, err)
		}
		return nil
	})
}
