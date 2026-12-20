package member

import (
	"context"
	"encoding/json"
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

func memberSMSRulesInput(t *testing.T, minutes, attempts, interval int) model.MemberSMSConfig {
	t.Helper()
	var input model.MemberSMSConfig
	raw := fmt.Sprintf(`{"allowedPrefixes":["+86"],"hourLimit":5,"dayLimit":10,"tenantDayLimit":100,"codeExpireMinutes":%d,"maxAttempts":%d,"resendIntervalSeconds":%d}`, minutes, attempts, interval)
	if err := json.Unmarshal([]byte(raw), &input); err != nil {
		t.Fatal(err)
	}
	return input
}

func assertMemberSMSRules(t *testing.T, config model.MemberSMSConfig, minutes, attempts, interval int) error {
	t.Helper()
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	var fields map[string]any
	if err = json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for key, expected := range map[string]int{"codeExpireMinutes": minutes, "maxAttempts": attempts, "resendIntervalSeconds": interval} {
		if fields[key] != float64(expected) {
			return fmt.Errorf("SMS rule %s: got %v want %d", key, fields[key], expected)
		}
	}
	return nil
}

func TestMemberSMSRulesConfigurationPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		config, err := NewMemberAuthService().SMSConfig(ctx)
		if err != nil {
			return err
		}
		if err = assertMemberSMSRules(t, config, 5, 5, 60); err != nil {
			return err
		}
		for _, limits := range [][3]int{{0, 5, 60}, {31, 5, 60}, {5, 0, 60}, {5, 11, 60}, {5, 5, 29}, {5, 5, 301}} {
			if err = NewMemberAuthService().SMSUpdate(ctx, memberSMSRulesInput(t, limits[0], limits[1], limits[2])); err == nil || !hasErrorKey(err, "member_auth.invalid_sms_config") {
				return fmt.Errorf("out-of-range SMS rules accepted: %v, %v", limits, err)
			}
		}
		input := memberSMSRulesInput(t, 2, 7, 90)
		if err = NewMemberAuthService().SMSUpdate(ctx, input); err != nil {
			return err
		}
		config, err = NewMemberAuthService().SMSConfig(ctx)
		if err != nil {
			return err
		}
		if err = assertMemberSMSRules(t, config, 2, 7, 90); err != nil {
			return err
		}
		if err = NewMemberAuthService().SMSUpdate(ctx, input); err == nil || !hasErrorKey(err, "member_auth.config_changed") {
			return fmt.Errorf("stale configuration overwrote the saved SMS rules")
		}
		input.Version = config.Version
		if err = NewMemberAuthService().SMSUpdate(bizctx.WithValues(ctx, bizctx.Values{UserID: f.User}), input); err == nil {
			return fmt.Errorf("user without SMS manage permission changed the rules")
		}
		other, err := memberSMSConfigTx(ctx, tx, "other-tenant")
		if err != nil {
			return err
		}
		if other.Configured {
			return fmt.Errorf("another tenant can read these SMS rules")
		}
		for _, limits := range [][3]int{{1, 1, 30}, {30, 10, 300}} {
			input = memberSMSRulesInput(t, limits[0], limits[1], limits[2])
			input.Version = config.Version
			if err = NewMemberAuthService().SMSUpdate(ctx, input); err != nil {
				return err
			}
			config, err = NewMemberAuthService().SMSConfig(ctx)
			if err != nil {
				return err
			}
			if err = assertMemberSMSRules(t, config, limits[0], limits[1], limits[2]); err != nil {
				return err
			}
		}
		return nil
	})
}

func TestMemberSMSRulesControlSendVerifyAndExpiryPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("sms-rules-%d", f.Actor)})
		if err := notificationservice.NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "http", Endpoint: "https://sms.example.invalid/send", Token: "test-channel-token"}); err != nil {
			return err
		}
		templateID := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.SmsTemplate.Ctx(ctx).TX(tx).Data(do.SmsTemplate{Id: templateID, TenantId: "default", Name: "OTP rules test", Code: fmt.Sprint(templateID), Content: "验证码 {{code}}", Status: 1}).Insert()); err != nil {
			return err
		}
		config := memberSMSRulesInput(t, 2, 7, 90)
		config.Enabled, config.AllowRegistration, config.TemplateID = true, true, templateID
		if err := NewMemberAuthService().SMSUpdate(ctx, config); err != nil {
			return err
		}
		code, calls := "", 0
		send := func(_ context.Context, prepared smsservice.SmsPreparedSend, _ string, _ model.NotificationChannelInput, _ time.Duration) (string, error) {
			code, calls = prepared.Variables["code"], calls+1
			return "test-message", nil
		}
		verifier, _ := memberoauth.Random()
		requestID, _ := memberoauth.Random()
		// 每次用不同的号码：同一号码每小时输错次数的计数在 Redis 里，不随测试事务回滚，反复运行会累计到上限。
		phone := fmt.Sprintf("+86138%08d", snowflake.GenID()%100000000)
		input := model.MemberSMSSendInput{Phone: phone, Purpose: "login", RequestID: requestID, Challenge: memberoauth.Hash(verifier)}
		result, err := NewMemberAuthService().smsSend(ctx, input, send)
		if err != nil {
			return err
		}
		if result.ExpiresIn < 115 || result.ExpiresIn > 120 || result.RetryAfter < 85 || result.RetryAfter > 90 {
			return fmt.Errorf("send did not use configured expiry/cooldown: %+v", result)
		}
		wrong := "000000"
		if code == wrong {
			wrong = "111111"
		}
		for attempt := 1; attempt <= 7; attempt++ {
			if _, err = NewMemberAuthService().SMSVerify(ctx, model.MemberSMSVerifyInput{ChallengeID: result.ChallengeID, Code: wrong, Verifier: verifier}); err == nil {
				return fmt.Errorf("wrong OTP accepted")
			}
			challenge, err := memberSMSChallengeTx(ctx, tx, "default", result.ChallengeID)
			if err != nil {
				return err
			}
			if challenge.Attempts != attempt || (attempt < 7 && challenge.Status != "active") || (attempt == 7 && (challenge.Status != "failed" || challenge.CodeMac != "")) {
				return fmt.Errorf("configured attempt limit not enforced at attempt %d", attempt)
			}
		}
		if _, err = NewMemberAuthService().SMSVerify(ctx, model.MemberSMSVerifyInput{ChallengeID: result.ChallengeID, Code: code, Verifier: verifier}); err == nil {
			return fmt.Errorf("locked OTP accepted after configured limit")
		}
		age := func(id int64, seconds int) error {
			return pgmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: "default", Id: id}).Data(do.TenantMemberSmsChallenge{CreatedAt: gtime.New(time.Now().Add(-time.Duration(seconds) * time.Second))}).Update())
		}
		if err = age(result.ChallengeID, 70); err != nil {
			return err
		}
		repeat, err := NewMemberAuthService().smsSend(ctx, input, send)
		if err != nil {
			return err
		}
		if calls != 1 || repeat.ChallengeID != result.ChallengeID || repeat.RetryAfter < 15 || repeat.RetryAfter > 20 {
			return fmt.Errorf("idempotent send did not keep the remaining configured cooldown")
		}
		input.RequestID, _ = memberoauth.Random()
		if _, err = NewMemberAuthService().smsSend(ctx, input, send); err == nil || !hasErrorKey(err, "member_auth.sms_rate_limited") {
			return fmt.Errorf("configured 90-second cooldown allowed a send after 70 seconds")
		}
		if err = age(result.ChallengeID, 95); err != nil {
			return err
		}
		second, err := NewMemberAuthService().smsSend(ctx, input, send)
		if err != nil {
			return err
		}
		changed := memberSMSRulesInput(t, 1, 3, 30)
		changed.Enabled, changed.AllowRegistration, changed.TemplateID, changed.Version = true, true, templateID, 1
		if err = NewMemberAuthService().SMSUpdate(ctx, changed); err != nil {
			return err
		}
		if _, err = NewMemberAuthService().SMSVerify(ctx, model.MemberSMSVerifyInput{ChallengeID: second.ChallengeID, Code: code, Verifier: verifier}); err == nil {
			return fmt.Errorf("code from a previous configuration version remained valid")
		}
		if err = age(second.ChallengeID, 45); err != nil {
			return err
		}
		input.RequestID, _ = memberoauth.Random()
		third, err := NewMemberAuthService().smsSend(ctx, input, send)
		if err != nil {
			return err
		}
		if third.ExpiresIn < 55 || third.ExpiresIn > 60 || third.RetryAfter < 25 || third.RetryAfter > 30 {
			return fmt.Errorf("new sends did not use updated SMS rules")
		}
		if err = pgmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: "default", Id: third.ChallengeID}).Data(do.TenantMemberSmsChallenge{ExpiresAt: gtime.New(time.Now().Add(-time.Second))}).Update()); err != nil {
			return err
		}
		if _, err = NewMemberAuthService().SMSVerify(ctx, model.MemberSMSVerifyInput{ChallengeID: third.ChallengeID, Code: code, Verifier: verifier}); err == nil {
			return fmt.Errorf("expired code accepted")
		}
		return nil
	})
}
