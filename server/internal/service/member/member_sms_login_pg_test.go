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

// 已绑定登录手机号的会员：短信登录直接登录这个会员（不走注册确认），记下最近登录时间，验证码改成 completed 并清掉校验值和号码
// 密文；已登录会员用这个手机号收短信再验证，拿到 sms 来源的一次性许可，可以用来改邮箱。没绑在本人名下的号码不发再验证短信。
func TestRegisteredPhoneSMSLoginAndReauthenticationPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 每次用不同的来源和号码：按来源、按号码的计数在 Redis 里，不随测试事务回滚。
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("sms-login-%d", snowflake.GenID())})
		if err := notificationservice.NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "http", Endpoint: "https://sms.example.invalid/send", Token: "test-channel-token"}); err != nil {
			return err
		}
		templateID := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.SmsTemplate.Ctx(ctx).TX(tx).Data(do.SmsTemplate{Id: templateID, TenantId: "default", Name: "OTP login test", Code: fmt.Sprint(templateID), Content: "验证码 {{code}}", Status: 1}).Insert()); err != nil {
			return err
		}
		if err := NewMemberAuthService().SMSUpdate(ctx, model.MemberSMSConfig{Enabled: true, AllowRegistration: true, TemplateID: templateID, AllowedPrefixes: []string{"+86"}, HourLimit: 5, DayLimit: 10, TenantDayLimit: 100, CodeExpireMinutes: 5, MaxAttempts: 5, ResendIntervalSeconds: 60}); err != nil {
			return err
		}
		m, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		phoneIdentity, phone, err := attachTestLoginPhoneTx(ctx, tx, m.Id)
		if err != nil {
			return err
		}
		code := ""
		send := func(_ context.Context, prepared smsservice.SmsPreparedSend, to string, _ model.NotificationChannelInput, _ time.Duration) (string, error) {
			if to != phone {
				t.Fatalf("OTP sent to %s, want the member's phone", to)
			}
			code = prepared.Variables["code"]
			return "test-message", nil
		}
		// sendAndVerify 发一条验证码再用它验证，返回挑战编号和验证结果。
		sendAndVerify := func(input model.MemberSMSSendInput, verifyAuth model.MemberPortalAuthenticatedInput) (int64, *model.MemberAuthResult, error) {
			verifier, _ := memberoauth.Random()
			input.RequestID, _ = memberoauth.Random()
			input.Challenge = memberoauth.Hash(verifier)
			sent, err := NewMemberAuthService().smsSend(ctx, input, send)
			if err != nil {
				return 0, nil, err
			}
			result, err := NewMemberAuthService().SMSVerify(ctx, model.MemberSMSVerifyInput{ChallengeID: sent.ChallengeID, Code: code, Verifier: verifier, Auth: verifyAuth})
			return sent.ChallengeID, result, err
		}
		assertCompleted := func(challengeID int64) error {
			c, err := memberSMSChallengeTx(ctx, tx, "default", challengeID)
			if err != nil {
				return err
			}
			if c.Status != "completed" || c.CodeMac != "" || c.PhoneCipher != "" || c.ConsumedAt == nil {
				t.Fatalf("used OTP %d: status=%s code kept=%v phone kept=%v", challengeID, c.Status, c.CodeMac != "", c.PhoneCipher != "")
			}
			// 下一条短信要越过重发间隔，把这一条的发送时间调早。
			return pgmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: "default", Id: challengeID}).
				Data(do.TenantMemberSmsChallenge{CreatedAt: gtime.New(time.Now().Add(-10 * time.Minute))}).Update())
		}

		loginID, login, err := sendAndVerify(model.MemberSMSSendInput{Phone: phone, Purpose: "login"}, model.MemberPortalAuthenticatedInput{})
		if err != nil {
			return err
		}
		if login.Status != "authenticated" || login.AccessToken == "" || login.MemberID != m.Id {
			t.Fatalf("a registered phone must sign its member in directly, got %+v", login)
		}
		if err = NewMemberAuthService().Logout(ctx, portalSessionFromToken(t, ctx, login.AccessToken)); err != nil {
			return err
		}
		lastLogin, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: "default", Id: m.Id}).Value("last_login_at")
		if err != nil {
			return err
		}
		if lastLogin.IsNil() {
			t.Fatal("SMS login did not record the member's last login time")
		}
		if err = assertCompleted(loginID); err != nil {
			return err
		}

		reauth := model.MemberSMSSendInput{Phone: fmt.Sprintf("+86137%08d", snowflake.GenID()%100000000), Purpose: "reauth", Action: "change_email", Auth: auth}
		if _, _, err = sendAndVerify(reauth, auth); !hasErrorKey(err, "member_auth.reauthentication_failed") {
			t.Fatalf("a reauthentication code was sent to a number not bound to the member: %v", err)
		}
		reauth.Phone = phone
		reauthID, verified, err := sendAndVerify(reauth, auth)
		if err != nil {
			return err
		}
		if verified.Status != "reauthenticated" || verified.Grant == "" {
			t.Fatalf("SMS reauthentication must return an operation grant, got %+v", verified)
		}
		if err = assertCompleted(reauthID); err != nil {
			return err
		}
		grant, err := memberConsumeOperationTx(ctx, tx, auth, verified.Grant, "change_email")
		if err != nil {
			return err
		}
		if grant.SourceKind != "sms" || grant.SourceId != phoneIdentity.Id {
			t.Fatalf("SMS reauthentication grant source: %s %d", grant.SourceKind, grant.SourceId)
		}
		// 本人注销后，短信通过只下发二次验证票据，验证器通过后才能登录原账号。
		key, err := deleteMemberWithMfaTx(ctx, tx, m.Id)
		if err != nil {
			return err
		}
		_, first, err := sendAndVerify(model.MemberSMSSendInput{Phone: phone, Purpose: "login"}, model.MemberPortalAuthenticatedInput{})
		if err != nil {
			return err
		}
		done := completeRestoringMfa(t, ctx, tx, m.Id, first, key, 1)
		return NewMemberAuthService().Logout(ctx, portalSessionFromToken(t, ctx, done.AccessToken))
	})
}
