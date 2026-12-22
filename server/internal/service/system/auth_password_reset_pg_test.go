package system

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/captcha"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/passwordreset"
	systemauth "vogo/internal/service/system/auth"
	systemconfig "vogo/internal/service/system/config"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

const resetTestOldPassword = "Reset-Old-Pass-8261!"

// captureAdminPasswordResetDeliveries 把投递换成同步记录，返回记录到的投递。
func captureAdminPasswordResetDeliveries(t *testing.T) *[]passwordreset.Delivery {
	t.Helper()
	deliveries := &[]passwordreset.Delivery{}
	previous := systemauth.AdminPasswordResetDeliver
	systemauth.AdminPasswordResetDeliver = func(_ context.Context, delivery passwordreset.Delivery) {
		*deliveries = append(*deliveries, delivery)
	}
	t.Cleanup(func() { systemauth.AdminPasswordResetDeliver = previous })
	return deliveries
}

// skipPasswordResetCaptcha 让不测图形验证码的找回密码测试不受其影响：校验总是通过。
func skipPasswordResetCaptcha(t *testing.T) {
	t.Helper()
	replacePasswordResetCaptcha(t, func(context.Context, string, string) error { return nil })
}

func replacePasswordResetCaptcha(t *testing.T, verify func(context.Context, string, string) error) {
	t.Helper()
	previous := systemauth.VerifyPasswordResetCaptcha
	systemauth.VerifyPasswordResetCaptcha = verify
	t.Cleanup(func() { systemauth.VerifyPasswordResetCaptcha = previous })
}

// passwordResetTestContext 准备找回密码测试：设置签发密钥、跳过图形验证码，并用一个独立的来源 IP，避免与其他测试共用 IP 限额。
func passwordResetTestContext(t *testing.T) context.Context {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	skipPasswordResetCaptcha(t)
	id := snowflake.GenID()
	return bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.18.%d.%d", id%250, (id/250)%250), TraceID: "pwreset-test"})
}

// createPasswordResetTestUser 在 tenantID 建一个已提交的后台账号，测试结束清理账号及找回密码写下的日志、站内信和会话版本。
func createPasswordResetTestUser(t *testing.T, tenantID, username string, row do.AdminUser) int64 {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(resetTestOldPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	userID := snowflake.GenID()
	row.Id, row.TenantId, row.Username, row.Password, row.RealName = userID, tenantID, username, string(hash), "找回密码测试"
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: 1, Username: "admin"})
	if err := tenancy.WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(txCtx).TX(tx).Data(row).Insert()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		systemsession.CleanupAdminSessionCache(cleanupCtx, tenantID, userID)
		for _, statement := range []string{
			"DELETE FROM shared.admin_notice WHERE tenant_id=$1 AND id IN (SELECT notice_id FROM shared.admin_notice_recipient WHERE tenant_id=$1 AND user_id=$2)",
			"DELETE FROM shared.admin_notice_recipient WHERE tenant_id=$1 AND user_id=$2",
			"DELETE FROM shared.sys_log WHERE tenant_id=$1 AND user_id=$2",
			"DELETE FROM shared.auth_session_version WHERE tenant_id=$1 AND principal_id=$2",
			"DELETE FROM shared.admin_user WHERE tenant_id=$1 AND id=$2",
		} {
			if _, err := g.DB().Exec(cleanupCtx, statement, tenantID, userID); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	return userID
}

func uniqueResetUsername(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, snowflake.GenID())
}

func adminSessionVersionForTest(t *testing.T, tenantID string, userID int64) int64 {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT COALESCE(MAX(version),0) FROM shared.auth_session_version WHERE tenant_id=$1 AND principal_type='admin' AND principal_id=$2", tenantID, userID)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int64()
}

// 第一步无论账号是否存在、是否停用、是否在有效期、是否允许本地登录、是否绑定该方式，返回都相同；
// 只有可以找回且绑定了该方式的账号才真正投递验证码。
func TestAdminPasswordResetSendDoesNotRevealAccountsPostgres(t *testing.T) {
	ctx := passwordResetTestContext(t)
	deliveries := captureAdminPasswordResetDeliveries(t)
	tenant := consts.DefaultTenantId
	past := gtime.New(time.Now().Add(-time.Hour))
	cases := []struct {
		name      string
		channel   string
		row       *do.AdminUser
		delivered string
	}{
		{"eligible email", passwordreset.ChannelEmail, &do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Email: "reset-ok@example.com"}, "reset-ok@example.com"},
		{"eligible sms", passwordreset.ChannelSMS, &do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Phone: "13800138000"}, "13800138000"},
		{"disabled", passwordreset.ChannelEmail, &do.AdminUser{Status: consts.StatusDisabled, LocalLoginEnabled: true, Email: "reset-disabled@example.com"}, ""},
		{"expired validity", passwordreset.ChannelEmail, &do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Email: "reset-expired@example.com", ValidUntil: past}, ""},
		{"local login disabled", passwordreset.ChannelEmail, &do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: false, Email: "reset-sso@example.com"}, ""},
		{"email not bound", passwordreset.ChannelEmail, &do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Phone: "13800138001"}, ""},
		{"phone not bound", passwordreset.ChannelSMS, &do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Email: "reset-nophone@example.com"}, ""},
		{"no such account", passwordreset.ChannelEmail, nil, ""},
	}
	for _, tc := range cases {
		username := uniqueResetUsername("pwreset")
		if tc.row != nil {
			createPasswordResetTestUser(t, tenant, username, *tc.row)
		}
		before := len(*deliveries)
		out, err := systemauth.New().SendPasswordResetCode(ctx, model.AdminPasswordResetSendInput{TenantID: tenant, Username: username, Channel: tc.channel})
		if err != nil {
			t.Fatalf("%s: send must answer like every other account, got %v", tc.name, err)
		}
		if out.Message != passwordreset.SentMessage(ctx) || out.RetryAfterSeconds != 60 {
			t.Fatalf("%s: response must be the uniform one, got %+v", tc.name, out)
		}
		sent := (*deliveries)[before:]
		if tc.delivered == "" {
			if len(sent) != 0 {
				t.Fatalf("%s: no code may be sent", tc.name)
			}
			continue
		}
		if len(sent) != 1 || sent[0].Receiver != tc.delivered || sent[0].Channel != tc.channel || sent[0].TenantID != tenant || len(sent[0].Code) != 6 {
			t.Fatalf("%s: exactly one code must go to the bound receiver, got %d deliveries", tc.name, len(sent))
		}
	}
}

// 同一账号 60 秒内第二次发送被拒绝；账号不存在时同样计数，拒绝本身不暴露账号是否存在。
func TestAdminPasswordResetSendIsThrottledPerAccountPostgres(t *testing.T) {
	ctx := passwordResetTestContext(t)
	captureAdminPasswordResetDeliveries(t)
	for _, exists := range []bool{true, false} {
		username := uniqueResetUsername("pwthrottle")
		if exists {
			createPasswordResetTestUser(t, consts.DefaultTenantId, username, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Email: "throttle@example.com"})
		}
		in := model.AdminPasswordResetSendInput{TenantID: consts.DefaultTenantId, Username: username, Channel: passwordreset.ChannelEmail}
		if _, err := systemauth.New().SendPasswordResetCode(ctx, in); err != nil {
			t.Fatal(err)
		}
		if _, err := systemauth.New().SendPasswordResetCode(ctx, in); err == nil || !strings.Contains(err.Error(), "操作过于频繁") {
			t.Fatalf("exists=%v: a second send inside 60 seconds must be throttled, got %v", exists, err)
		}
	}
}

// 发送找回密码验证码前必须通过图形验证码（真实的 Redis 校验）：不带返回 captcha_required，答错返回 captcha_invalid，
// 两种情况都不投递、也不占用账号的 60 秒发送间隔。
func TestAdminPasswordResetSendRequiresCaptchaPostgres(t *testing.T) {
	ctx := passwordResetTestContext(t)
	replacePasswordResetCaptcha(t, captcha.Verify)
	deliveries := captureAdminPasswordResetDeliveries(t)
	username := uniqueResetUsername("pwcaptcha")
	createPasswordResetTestUser(t, consts.DefaultTenantId, username, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Email: "captcha@example.com"})
	in := model.AdminPasswordResetSendInput{TenantID: consts.DefaultTenantId, Username: username, Channel: passwordreset.ChannelEmail}

	_, err := systemauth.New().SendPasswordResetCode(ctx, in)
	requireCaptchaCode(t, err, consts.CodeCaptchaRequired, "missing captcha")
	challenge, err := captcha.Issue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 答案只由验证码字母表里的字符组成，"!!!!!" 不可能答对。
	in.CaptchaID, in.CaptchaAnswer = challenge.ID, "!!!!!"
	_, err = systemauth.New().SendPasswordResetCode(ctx, in)
	requireCaptchaCode(t, err, consts.CodeCaptchaInvalid, "wrong captcha")
	if len(*deliveries) != 0 {
		t.Fatalf("no code may be sent without a passed captcha, got %d deliveries", len(*deliveries))
	}

	skipPasswordResetCaptcha(t)
	if _, err := systemauth.New().SendPasswordResetCode(ctx, in); err != nil {
		t.Fatalf("failed captchas must not use up the send interval: %v", err)
	}
	if len(*deliveries) != 1 {
		t.Fatalf("expected one delivery after the captcha passed, got %d", len(*deliveries))
	}
}

// 第二步：错误验证码、与旧密码相同都不能重置；成功后密码更新、清除改密要求和失败计数、旧会话失效、
// 写操作日志和站内信，同一验证码不能再用。
func TestAdminPasswordResetByCodePostgres(t *testing.T) {
	ctx := passwordResetTestContext(t)
	deliveries := captureAdminPasswordResetDeliveries(t)
	tenant := consts.DefaultTenantId
	username := uniqueResetUsername("pwreset_ok")
	userID := createPasswordResetTestUser(t, tenant, username, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true,
		Email: "reset-flow@example.com", MustChangePassword: true, LockedUntil: gtime.New(time.Now().Add(time.Hour))})
	if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, tenant, userID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	versionBefore := adminSessionVersionForTest(t, tenant, userID)
	if _, err := systemauth.New().SendPasswordResetCode(ctx, model.AdminPasswordResetSendInput{TenantID: tenant, Username: username, Channel: passwordreset.ChannelEmail}); err != nil {
		t.Fatal(err)
	}
	if len(*deliveries) != 1 {
		t.Fatalf("expected one delivery, got %d", len(*deliveries))
	}
	code := (*deliveries)[0].Code
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	const newPassword = "Reset-New-Pass-7395!"
	reset := model.AdminPasswordResetInput{TenantID: tenant, Username: username, Code: wrong, NewPassword: newPassword}
	if err := systemauth.New().ResetPasswordByCode(ctx, reset); err == nil || !strings.Contains(err.Error(), "验证码错误或已过期") {
		t.Fatalf("a wrong code must be rejected, got %v", err)
	}
	reset.Code = code
	reset.NewPassword = "weak"
	if err := systemauth.New().ResetPasswordByCode(ctx, reset); err == nil || !strings.Contains(err.Error(), "密码") {
		t.Fatalf("a weak password must be rejected by the policy, got %v", err)
	}
	reset.NewPassword = resetTestOldPassword
	if err := systemauth.New().ResetPasswordByCode(ctx, reset); err == nil || !strings.Contains(err.Error(), "新密码不能与旧密码相同") {
		t.Fatalf("the old password must be rejected, got %v", err)
	}
	reset.NewPassword = newPassword
	if err := systemauth.New().ResetPasswordByCode(ctx, reset); err != nil {
		t.Fatalf("the right code must reset the password: %v", err)
	}
	var user struct {
		Password            string      `json:"password"`
		MustChangePassword  bool        `json:"must_change_password"`
		LockedUntil         *gtime.Time `json:"locked_until"`
		LoginFailureResetAt *gtime.Time `json:"login_failure_reset_at"`
	}
	if err := g.DB().GetScan(context.Background(), &user, "SELECT password, must_change_password, locked_until, login_failure_reset_at FROM shared.admin_user WHERE tenant_id=$1 AND id=$2", tenant, userID); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(newPassword)) != nil {
		t.Fatal("the new password must be stored")
	}
	if user.MustChangePassword || user.LoginFailureResetAt == nil {
		t.Fatalf("reset must clear must-change and the failure count: %+v", user)
	}
	// 手动锁定由管理员解除：能收邮件的人自己找回密码不能顺带解锁。
	if user.LockedUntil == nil || !user.LockedUntil.After(gtime.Now()) {
		t.Fatalf("reset must keep the manual lock: %+v", user)
	}
	if after := adminSessionVersionForTest(t, tenant, userID); after <= versionBefore {
		t.Fatalf("reset must revoke existing sessions: version %d -> %d", versionBefore, after)
	}
	audit, err := g.DB().GetValue(context.Background(), "SELECT request_body FROM shared.sys_log WHERE tenant_id=$1 AND user_id=$2 AND title='operlog.title' AND text_params->'action'->>'key'='operlog.actions.forgot-password'", tenant, userID)
	if err != nil || audit.IsEmpty() {
		t.Fatalf("reset must write an operation log: %v", err)
	}
	if strings.Contains(audit.String(), code) || strings.Contains(audit.String(), newPassword) {
		t.Fatal("the operation log must not contain the code or the password")
	}
	notices, err := g.DB().GetValue(context.Background(), "SELECT COUNT(*) FROM shared.admin_notice_recipient WHERE tenant_id=$1 AND user_id=$2", tenant, userID)
	if err != nil || notices.Int() != 1 {
		t.Fatalf("reset must send one inbox message, got %v (%v)", notices, err)
	}
	reset.NewPassword = "Reset-Another-Pass-4826!"
	if err := systemauth.New().ResetPasswordByCode(ctx, reset); err == nil || !strings.Contains(err.Error(), "验证码错误或已过期") {
		t.Fatalf("a used code must not reset again, got %v", err)
	}
}

// 输错 5 次后验证码作废，正确的验证码也不能再用。
func TestAdminPasswordResetCodeLocksAfterWrongAttemptsPostgres(t *testing.T) {
	ctx := passwordResetTestContext(t)
	deliveries := captureAdminPasswordResetDeliveries(t)
	username := uniqueResetUsername("pwreset_guess")
	createPasswordResetTestUser(t, consts.DefaultTenantId, username, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Email: "guess@example.com"})
	if _, err := systemauth.New().SendPasswordResetCode(ctx, model.AdminPasswordResetSendInput{TenantID: consts.DefaultTenantId, Username: username, Channel: passwordreset.ChannelEmail}); err != nil {
		t.Fatal(err)
	}
	code := (*deliveries)[0].Code
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	reset := model.AdminPasswordResetInput{TenantID: consts.DefaultTenantId, Username: username, Code: wrong, NewPassword: "Reset-Guess-Pass-5173!"}
	for attempt := 1; attempt <= passwordreset.MaxAttempts; attempt++ {
		if err := systemauth.New().ResetPasswordByCode(ctx, reset); err == nil {
			t.Fatalf("wrong attempt %d must fail", attempt)
		}
	}
	reset.Code = code
	if err := systemauth.New().ResetPasswordByCode(ctx, reset); err == nil || !strings.Contains(err.Error(), "验证码错误或已过期") {
		t.Fatalf("the right code must be rejected after %d wrong attempts, got %v", passwordreset.MaxAttempts, err)
	}
}

// 验证码属于签发它的租户：另一个租户里同名账号不能用它重置密码。
func TestAdminPasswordResetCodeIsTenantScopedPostgres(t *testing.T) {
	ctx := passwordResetTestContext(t)
	deliveries := captureAdminPasswordResetDeliveries(t)
	other := pgtest.NewTenant(t)
	username := uniqueResetUsername("pwreset_tenant")
	createPasswordResetTestUser(t, consts.DefaultTenantId, username, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Email: "tenant-a@example.com"})
	otherID := createPasswordResetTestUser(t, other, username, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, Email: "tenant-b@example.com"})
	if _, err := systemauth.New().SendPasswordResetCode(ctx, model.AdminPasswordResetSendInput{TenantID: consts.DefaultTenantId, Username: username, Channel: passwordreset.ChannelEmail}); err != nil {
		t.Fatal(err)
	}
	code := (*deliveries)[0].Code
	err := systemauth.New().ResetPasswordByCode(ctx, model.AdminPasswordResetInput{TenantID: other, Username: username, Code: code, NewPassword: "Reset-Cross-Pass-6284!"})
	if err == nil || !strings.Contains(err.Error(), "验证码错误或已过期") {
		t.Fatalf("a code from another tenant must be rejected, got %v", err)
	}
	stored, err := g.DB().GetValue(context.Background(), "SELECT password FROM shared.admin_user WHERE tenant_id=$1 AND id=$2", other, otherID)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(stored.String()), []byte(resetTestOldPassword)) != nil {
		t.Fatalf("the other tenant's password must not change: %v", err)
	}
}

func TestAdminInvitationRequiresSameContactAndFirstLoginPostgres(t *testing.T) {
	ctx := passwordResetTestContext(t)
	tenant := consts.DefaultTenantId
	const email = "invite-user@example.com"
	for _, signedIn := range []bool{false, true} {
		username := uniqueResetUsername("invite")
		row := do.AdminUser{Status: 1, LocalLoginEnabled: true, Email: email}
		if signedIn {
			row.LastLoginAt = gtime.Now()
		}
		id := createPasswordResetTestUser(t, tenant, username, row)
		issue := func(address string) string {
			code, err := passwordreset.Issue(ctx, passwordreset.Invitation(tenant, id, address, false), id)
			if err != nil {
				t.Fatal(err)
			}
			return code
		}
		in := model.AdminPasswordResetInput{TenantID: tenant, Username: username, Invitation: true, NewPassword: "Initial-Update-743!", Code: issue("different@example.com")}
		if systemauth.New().ResetPasswordByCode(ctx, in) == nil {
			t.Fatal("accepted an invitation to a different address")
		}
		in.Code = issue(email)
		if err := systemauth.New().ResetPasswordByCode(ctx, in); (err == nil) == signedIn {
			t.Fatalf("activation after previous login=%v, error=%v", signedIn, err)
		}
		if systemauth.New().ResetPasswordByCode(ctx, in) == nil {
			t.Fatal("invitation reused")
		}
	}
}

// 找回密码时新密码和用过的重复：提示密码用过，但验证码不能作废，换一个密码用同一个验证码还能提交成功。
func TestAdminPasswordResetKeepsCodeWhenPasswordReusedPostgres(t *testing.T) {
	ctx := passwordResetTestContext(t)
	deliveries := captureAdminPasswordResetDeliveries(t)
	platform := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	if err := systemconfig.New().UpdateSettings(platform, model.ConfigUpdateInput{Values: map[string]string{systemconfig.PasswordHistoryCountKey: "3"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := systemconfig.New().UpdateSettings(platform, model.ConfigUpdateInput{Reset: []string{systemconfig.PasswordHistoryCountKey}}); err != nil {
			t.Errorf("restore password history count: %v", err)
		}
	})
	const usedBefore = "Reset-Used-Before-5172!"
	oldHash, err := bcrypt.GenerateFromPassword([]byte(usedBefore), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	tenant := consts.DefaultTenantId
	username := uniqueResetUsername("pwreset_reuse")
	createPasswordResetTestUser(t, tenant, username, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true,
		Email: "reset-reuse@example.com", PasswordHistory: gjson.New([]string{string(oldHash)})})
	if _, err := systemauth.New().SendPasswordResetCode(ctx, model.AdminPasswordResetSendInput{TenantID: tenant, Username: username, Channel: passwordreset.ChannelEmail}); err != nil {
		t.Fatal(err)
	}
	if len(*deliveries) != 1 {
		t.Fatalf("expected one delivery, got %d", len(*deliveries))
	}
	reset := model.AdminPasswordResetInput{TenantID: tenant, Username: username, Code: (*deliveries)[0].Code, NewPassword: usedBefore}
	if err := systemauth.New().ResetPasswordByCode(ctx, reset); err == nil || !strings.Contains(err.Error(), "最近 3 次") {
		t.Fatalf("a recently used password must be rejected, got %v", err)
	}
	reset.NewPassword = "Reset-Fresh-Pass-6283!"
	if err := systemauth.New().ResetPasswordByCode(ctx, reset); err != nil {
		t.Fatalf("the same code must still work after a rejected password: %v", err)
	}
}
