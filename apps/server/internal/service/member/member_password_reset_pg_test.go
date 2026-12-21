package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/captcha"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/passwordreset"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

const memberResetOldPassword = "Member-Old-Pass-8261!"

// captureMemberPasswordResetDeliveries 把投递换成同步记录，返回记录到的投递。
func captureMemberPasswordResetDeliveries(t *testing.T) *[]passwordreset.Delivery {
	t.Helper()
	deliveries := &[]passwordreset.Delivery{}
	previous := memberPasswordResetDeliver
	memberPasswordResetDeliver = func(_ context.Context, delivery passwordreset.Delivery) {
		*deliveries = append(*deliveries, delivery)
	}
	t.Cleanup(func() { memberPasswordResetDeliver = previous })
	return deliveries
}

// skipMemberPasswordResetCaptcha 让不测图形验证码的找回密码测试不受其影响：校验总是通过。
func skipMemberPasswordResetCaptcha(t *testing.T) {
	t.Helper()
	replaceMemberPasswordResetCaptcha(t, func(context.Context, string, string) error { return nil })
}

func replaceMemberPasswordResetCaptcha(t *testing.T, verify func(context.Context, string, string) error) {
	t.Helper()
	previous := verifyMemberPasswordResetCaptcha
	verifyMemberPasswordResetCaptcha = verify
	t.Cleanup(func() { verifyMemberPasswordResetCaptcha = previous })
}

type memberResetFixture struct {
	status        int
	localLogin    bool
	email         string
	emailVerified bool
	phone         string
	identityStat  string
}

// createMemberResetFixture 在默认租户建一个会员；phone 非空时再建一条手机号身份。返回会员 ID 和用户名。
func createMemberResetFixture(ctx context.Context, tx gdb.TX, in memberResetFixture) (int64, string, error) {
	id := snowflake.GenID()
	userID, err := generateMemberUserID()
	if err != nil {
		return 0, "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(memberResetOldPassword), bcrypt.MinCost)
	if err != nil {
		return 0, "", err
	}
	username := fmt.Sprintf("reset_member_%d", id)
	data := do.TenantMember{Id: id, TenantId: consts.DefaultTenantId, UserId: userID, Username: username,
		Password: string(hash), Email: in.email, Status: in.status, LocalLoginEnabled: in.localLogin}
	if in.emailVerified {
		data.EmailVerifiedAt = gtime.Now()
	}
	if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
		return 0, "", err
	}
	if in.phone == "" {
		return id, username, nil
	}
	phoneHash, err := memberPhoneHash(ctx, consts.DefaultTenantId, in.phone)
	if err != nil {
		return 0, "", err
	}
	status := in.identityStat
	if status == "" {
		status = "active"
	}
	_, err = dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberPhoneIdentity{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, MemberId: id,
		PhoneCipher: "test-cipher", PhoneHash: phoneHash, HashKeyVersion: "test", PhoneMasked: "+86***",
		Status: status, VerifiedAt: gtime.Now()}).Insert()
	return id, username, err
}

func memberResetPhone() string {
	return fmt.Sprintf("+86139%08d", snowflake.GenID()%100_000_000)
}

func memberResetContext(ctx context.Context) context.Context {
	id := snowflake.GenID()
	return bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.19.%d.%d", id%250, (id/250)%250)})
}

// 会员找回密码第一步：无论号码或账号是否存在、会员是否停用、是否允许账号密码登录、是否绑定邮箱，返回都相同；
// 只有可以找回且绑定了该方式的会员才真正投递验证码。
func TestMemberPasswordResetSendDoesNotRevealMembersPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	skipMemberPasswordResetCaptcha(t)
	deliveries := captureMemberPasswordResetDeliveries(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = memberResetContext(ctx)
		cases := []struct {
			name      string
			channel   string
			fixture   *memberResetFixture
			delivered bool
		}{
			{"sms eligible", passwordreset.ChannelSMS, &memberResetFixture{status: consts.StatusEnabled, localLogin: true, phone: memberResetPhone()}, true},
			{"sms unknown phone", passwordreset.ChannelSMS, nil, false},
			{"sms disabled member", passwordreset.ChannelSMS, &memberResetFixture{status: consts.StatusDisabled, localLogin: true, phone: memberResetPhone()}, false},
			{"sms no password login", passwordreset.ChannelSMS, &memberResetFixture{status: consts.StatusEnabled, localLogin: false, phone: memberResetPhone()}, false},
			{"sms unlinked phone", passwordreset.ChannelSMS, &memberResetFixture{status: consts.StatusEnabled, localLogin: true, phone: memberResetPhone(), identityStat: "unlinked"}, false},
			{"email eligible", passwordreset.ChannelEmail, &memberResetFixture{status: consts.StatusEnabled, localLogin: true, email: "member-reset@example.com", emailVerified: true}, true},
			{"email unverified", passwordreset.ChannelEmail, &memberResetFixture{status: consts.StatusEnabled, localLogin: true, email: "member-unverified@example.com"}, false},
			{"email not bound", passwordreset.ChannelEmail, &memberResetFixture{status: consts.StatusEnabled, localLogin: true}, false},
			{"email unknown account", passwordreset.ChannelEmail, nil, false},
		}
		for _, tc := range cases {
			in := model.MemberPasswordResetSendInput{TenantID: consts.DefaultTenantId, Channel: tc.channel}
			receiver := ""
			if tc.fixture != nil {
				_, username, err := createMemberResetFixture(ctx, tx, *tc.fixture)
				if err != nil {
					return err
				}
				in.Phone, in.Username, receiver = tc.fixture.phone, username, tc.fixture.email
				if tc.channel == passwordreset.ChannelSMS {
					receiver = tc.fixture.phone
				}
			} else {
				in.Phone, in.Username = memberResetPhone(), fmt.Sprintf("missing_%d", snowflake.GenID())
			}
			before := len(*deliveries)
			out, err := NewMemberService().SendPasswordResetCode(ctx, in)
			if err != nil {
				return fmt.Errorf("%s: send must answer like every other member, got %w", tc.name, err)
			}
			if out.Message != passwordreset.SentMessage(ctx) {
				return fmt.Errorf("%s: response must be the uniform one, got %+v", tc.name, out)
			}
			sent := (*deliveries)[before:]
			if !tc.delivered && len(sent) != 0 {
				return fmt.Errorf("%s: no code may be sent", tc.name)
			}
			if tc.delivered && (len(sent) != 1 || sent[0].Receiver != receiver || sent[0].Realm != passwordreset.RealmMember) {
				return fmt.Errorf("%s: exactly one code must go to the bound receiver, got %d deliveries", tc.name, len(sent))
			}
		}
		return nil
	})
}

// 会员发送找回密码验证码前必须通过图形验证码（真实的 Redis 校验）：不带返回 captcha_required，答错返回 captcha_invalid，
// 两种情况都不投递、也不占用号码的 60 秒发送间隔。
func TestMemberPasswordResetSendRequiresCaptchaPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	deliveries := captureMemberPasswordResetDeliveries(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = memberResetContext(ctx)
		phone := memberResetPhone()
		if _, _, err := createMemberResetFixture(ctx, tx, memberResetFixture{status: consts.StatusEnabled, localLogin: true, phone: phone}); err != nil {
			return err
		}
		in := model.MemberPasswordResetSendInput{TenantID: consts.DefaultTenantId, Channel: passwordreset.ChannelSMS, Phone: phone}
		if _, err := NewMemberService().SendPasswordResetCode(ctx, in); gerror.Code(err).Code() != consts.CodeCaptchaRequired {
			return fmt.Errorf("missing captcha: want code %d, got %v", consts.CodeCaptchaRequired, err)
		}
		challenge, err := captcha.Issue(ctx)
		if err != nil {
			return err
		}
		// 答案只由验证码字母表里的字符组成，"!!!!!" 不可能答对。
		in.CaptchaID, in.CaptchaAnswer = challenge.ID, "!!!!!"
		if _, err := NewMemberService().SendPasswordResetCode(ctx, in); gerror.Code(err).Code() != consts.CodeCaptchaInvalid {
			return fmt.Errorf("wrong captcha: want code %d, got %v", consts.CodeCaptchaInvalid, err)
		}
		if len(*deliveries) != 0 {
			return fmt.Errorf("no code may be sent without a passed captcha, got %d deliveries", len(*deliveries))
		}
		skipMemberPasswordResetCaptcha(t)
		if _, err := NewMemberService().SendPasswordResetCode(ctx, in); err != nil {
			return fmt.Errorf("failed captchas must not use up the send interval: %w", err)
		}
		if len(*deliveries) != 1 || (*deliveries)[0].Receiver != phone {
			return fmt.Errorf("expected one delivery to the bound phone after the captcha passed, got %d", len(*deliveries))
		}
		return nil
	})
}

// 会员找回密码第二步：错误验证码不能重置；成功后密码更新、全部会话失效、写认证审计；同一验证码不能再用。
func TestMemberPasswordResetByCodePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	skipMemberPasswordResetCaptcha(t)
	deliveries := captureMemberPasswordResetDeliveries(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = memberResetContext(ctx)
		for _, channel := range []string{passwordreset.ChannelSMS, passwordreset.ChannelEmail} {
			phone := memberResetPhone()
			memberID, username, err := createMemberResetFixture(ctx, tx, memberResetFixture{status: consts.StatusEnabled, localLogin: true, phone: phone, email: "member-flow@example.com", emailVerified: true})
			if err != nil {
				return err
			}
			if _, err := tx.Exec("INSERT INTO shared.auth_session_version (tenant_id, principal_type, principal_id, version) VALUES ($1, 'member', $2, 1)", consts.DefaultTenantId, memberID); err != nil {
				return err
			}
			before := len(*deliveries)
			if _, err := NewMemberService().SendPasswordResetCode(ctx, model.MemberPasswordResetSendInput{TenantID: consts.DefaultTenantId, Channel: channel, Phone: phone, Username: username}); err != nil {
				return err
			}
			if len(*deliveries) != before+1 {
				return fmt.Errorf("%s: expected one delivery", channel)
			}
			code := (*deliveries)[before].Code
			wrong := "000000"
			if code == wrong {
				wrong = "111111"
			}
			const newPassword = "Member-New-Pass-7395!"
			reset := model.MemberPasswordResetInput{TenantID: consts.DefaultTenantId, Channel: channel, Phone: phone, Username: username, Code: wrong, NewPassword: newPassword}
			if err := NewMemberService().ResetPasswordByCode(ctx, reset); err == nil || !hasErrorKey(err, "member_auth.password_reset_code_invalid") {
				return fmt.Errorf("%s: a wrong code must be rejected, got %v", channel, err)
			}
			reset.Code = code
			if err := NewMemberService().ResetPasswordByCode(ctx, reset); err != nil {
				return fmt.Errorf("%s: the right code must reset the password: %w", channel, err)
			}
			stored, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Id: memberID}).Value("password")
			if err != nil || bcrypt.CompareHashAndPassword([]byte(stored.String()), []byte(newPassword)) != nil {
				return fmt.Errorf("%s: the new password must be stored (%v)", channel, err)
			}
			version, err := tx.GetValue("SELECT version FROM shared.auth_session_version WHERE tenant_id=$1 AND principal_type='member' AND principal_id=$2", consts.DefaultTenantId, memberID)
			if err != nil || version.Int64() <= 1 {
				return fmt.Errorf("%s: reset must revoke every session, version=%v (%v)", channel, version, err)
			}
			events, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: consts.DefaultTenantId, MemberId: memberID, Action: "password_reset", Provider: channel}).Count()
			if err != nil || events != 1 {
				return fmt.Errorf("%s: reset must be audited once, got %d (%v)", channel, events, err)
			}
			reset.NewPassword = "Member-Another-Pass-4826!"
			if err := NewMemberService().ResetPasswordByCode(ctx, reset); err == nil || !hasErrorKey(err, "member_auth.password_reset_code_invalid") {
				return fmt.Errorf("%s: a used code must not reset again, got %v", channel, err)
			}
		}
		return nil
	})
}

// 找回密码时新密码和用过的重复：提示密码用过，但验证码不能作废，换一个密码用同一个验证码还能提交成功。
func TestMemberPasswordResetKeepsCodeWhenPasswordReusedPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	skipMemberPasswordResetCaptcha(t)
	deliveries := captureMemberPasswordResetDeliveries(t)
	platform := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	if err := systemconfig.New().UpdateSettings(platform, model.ConfigUpdateInput{Values: map[string]string{systemconfig.PasswordHistoryCountKey: "3"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := systemconfig.New().UpdateSettings(platform, model.ConfigUpdateInput{Reset: []string{systemconfig.PasswordHistoryCountKey}}); err != nil {
			t.Errorf("restore password history count: %v", err)
		}
	})
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = memberResetContext(ctx)
		phone := memberResetPhone()
		memberID, username, err := createMemberResetFixture(ctx, tx, memberResetFixture{status: consts.StatusEnabled, localLogin: true, phone: phone})
		if err != nil {
			return err
		}
		const usedBefore = "Member-Used-Before-5172!"
		oldHash, err := bcrypt.GenerateFromPassword([]byte(usedBefore), bcrypt.MinCost)
		if err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE shared.tenant_member SET password_history=$1 WHERE tenant_id=$2 AND id=$3",
			fmt.Sprintf(`[%q]`, string(oldHash)), consts.DefaultTenantId, memberID); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO shared.auth_session_version (tenant_id, principal_type, principal_id, version) VALUES ($1, 'member', $2, 1)", consts.DefaultTenantId, memberID); err != nil {
			return err
		}
		if _, err := NewMemberService().SendPasswordResetCode(ctx, model.MemberPasswordResetSendInput{TenantID: consts.DefaultTenantId, Channel: passwordreset.ChannelSMS, Phone: phone, Username: username}); err != nil {
			return err
		}
		if len(*deliveries) != 1 {
			return fmt.Errorf("expected one delivery, got %d", len(*deliveries))
		}
		reset := model.MemberPasswordResetInput{TenantID: consts.DefaultTenantId, Channel: passwordreset.ChannelSMS, Phone: phone, Username: username,
			Code: (*deliveries)[0].Code, NewPassword: usedBefore}
		if err := NewMemberService().ResetPasswordByCode(ctx, reset); !hasErrorKey(err, "user.password_reused") {
			return fmt.Errorf("a recently used password must be rejected, got %v", err)
		}
		reset.NewPassword = "Member-Fresh-Pass-6283!"
		if err := NewMemberService().ResetPasswordByCode(ctx, reset); err != nil {
			return fmt.Errorf("the same code must still work after a rejected password: %w", err)
		}
		return nil
	})
}
