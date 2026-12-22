package member

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationservice "vogo/internal/service/notification"
	smsservice "vogo/internal/service/sms"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 会员验证码短信的发送额度直接按短信发送记录统计：只数请求编号以 sys:auth: 开头的记录，按号码和时间窗口区分，
// 到达每号码每小时、每号码每天、每租户每天任一上限就拒绝发送。
func TestMemberSMSSendBudgetCountsAuthSendLogsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("sms-budget-%d", f.Actor)})
		if err := notificationservice.NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "http", Endpoint: "https://sms.example.invalid/send", Token: "test-channel-token"}); err != nil {
			return err
		}
		templateID := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.SmsTemplate.Ctx(ctx).TX(tx).Data(do.SmsTemplate{Id: templateID, TenantId: "default", Name: "OTP budget test", Code: fmt.Sprint(templateID), Content: "验证码 {{code}}", Status: 1}).Insert()); err != nil {
			return err
		}
		config := memberSMSRulesInput(t, 5, 5, 60)
		config.Enabled, config.AllowRegistration, config.TemplateID = true, true, templateID
		config.HourLimit, config.DayLimit, config.TenantDayLimit = 1, 2, 100000
		if err := NewMemberAuthService().SMSUpdate(ctx, config); err != nil {
			return err
		}
		sentLog := func(phone, kind string, age time.Duration) error {
			id := snowflake.GenID()
			phoneHash, err := smsservice.HashSMSPhone(ctx, phone)
			if err != nil {
				return err
			}
			if err := pgmodel.RequireOne(dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: id, TenantId: "default", RequestId: smsservice.SystemSmsRequestID(kind, id), TemplateCode: "otp", PhoneMasked: smsservice.MaskSMSPhone(phone), PhoneHash: phoneHash, Status: "sent"}).Insert()); err != nil {
				return err
			}
			if age == 0 {
				return nil
			}
			return pgmodel.RequireOne(dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: "default", Id: id}).Data(do.SmsSendLog{CreatedAt: gtime.New(time.Now().Add(-age))}).Update())
		}
		count := func(phone string, window time.Duration) (int, error) {
			phoneHash := ""
			if phone != "" {
				var err error
				if phoneHash, err = smsservice.HashSMSPhone(ctx, phone); err != nil {
					return 0, err
				}
			}
			return countMemberAuthSMSTx(ctx, tx, "default", phoneHash, time.Now().Add(-window))
		}

		// 统计口径：别的业务短信不算，超出窗口的不算，别的号码只算进租户总数。
		hourly, daily, other := "+8613800006791", "+8613800006792", "+8613800006793"
		tenantBefore, err := count("", 24*time.Hour)
		if err != nil {
			return err
		}
		for _, log := range []struct {
			phone, kind string
			age         time.Duration
		}{{hourly, "auth", 10 * time.Minute}, {hourly, "notification", 0}, {hourly, "auth", 25 * time.Hour}, {daily, "auth", 3 * time.Hour}, {daily, "auth", 5 * time.Hour}, {other, "auth", 3 * time.Hour}} {
			if err := sentLog(log.phone, log.kind, log.age); err != nil {
				return err
			}
		}
		for _, want := range []struct {
			phone  string
			window time.Duration
			sent   int
		}{{hourly, time.Hour, 1}, {hourly, 24 * time.Hour, 1}, {daily, time.Hour, 0}, {daily, 24 * time.Hour, 2}, {other, 24 * time.Hour, 1}, {"", 24 * time.Hour, tenantBefore + 4}} {
			sent, err := count(want.phone, want.window)
			if err != nil {
				return err
			}
			if sent != want.sent {
				return fmt.Errorf("phone %q in the last %s counted %d member verification SMS, want %d", want.phone, want.window, sent, want.sent)
			}
		}

		calls := 0
		send := func(context.Context, smsservice.SmsPreparedSend, string, model.NotificationChannelInput, time.Duration) (string, error) {
			calls++
			return "test-message", nil
		}
		sendTo := func(phone string) error {
			verifier, _ := memberoauth.Random()
			requestID, _ := memberoauth.Random()
			_, err := NewMemberAuthService().smsSend(ctx, model.MemberSMSSendInput{Phone: phone, Purpose: "login", RequestID: requestID, Challenge: memberoauth.Hash(verifier)}, send)
			return err
		}
		// 每号码每小时上限 1：过去 1 小时已发过 1 条，拒绝。
		if err := sendTo(hourly); err == nil || !hasErrorKey(err, "member_auth.sms_rate_limited") {
			return fmt.Errorf("hourly SMS budget not enforced: %v", err)
		}
		// 每号码每天上限 2：过去 1 小时没有发过，但过去 24 小时已发过 2 条，拒绝。
		if err := sendTo(daily); err == nil || !hasErrorKey(err, "member_auth.sms_rate_limited") {
			return fmt.Errorf("daily SMS budget not enforced: %v", err)
		}
		if calls != 0 {
			return fmt.Errorf("SMS over budget was still dispatched")
		}
		// 未到上限的号码照常发送，发出的这条也计入额度。
		if err := sendTo(other); err != nil {
			return err
		}
		if sent, err := count(other, time.Hour); err != nil || calls != 1 || sent != 1 {
			return fmt.Errorf("send within budget was not dispatched and recorded: calls=%d sent=%d err=%v", calls, sent, err)
		}

		// 每租户每天上限：把上限调到租户当天已发的条数，任何号码都不能再发。
		tenantSent, err := count("", 24*time.Hour)
		if err != nil {
			return err
		}
		saved, err := NewMemberAuthService().SMSConfig(ctx)
		if err != nil {
			return err
		}
		config.Version, config.TenantDayLimit = saved.Version, tenantSent
		if err := NewMemberAuthService().SMSUpdate(ctx, config); err != nil {
			return err
		}
		if err := sendTo("+8613800006794"); err == nil || !hasErrorKey(err, "member_auth.sms_rate_limited") {
			return fmt.Errorf("tenant daily SMS budget not enforced: %v", err)
		}
		if calls != 1 {
			return fmt.Errorf("SMS over the tenant budget was still dispatched")
		}
		return nil
	})
}
