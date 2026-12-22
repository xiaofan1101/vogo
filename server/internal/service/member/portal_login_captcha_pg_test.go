package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/captcha"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// skipPortalLoginCaptcha 让只验证限流的测试不受图形验证码影响：校验总是通过。
func skipPortalLoginCaptcha(t *testing.T) {
	t.Helper()
	previous := verifyPortalLoginCaptcha
	verifyPortalLoginCaptcha = func(context.Context, string, string) error { return nil }
	t.Cleanup(func() { verifyPortalLoginCaptcha = previous })
}

// 会员门户与后台相同：同一 IP 输错 3 次后，不带验证码返回 captcha_required，错的返回 captcha_invalid，
// 正确的验证码加正确密码可以登录；换一个 IP 不需要验证码。验证码本身由 internal/library/captcha 的测试覆盖，这里用固定的替身。
func TestPortalLoginRequiresCaptchaAfterThreeFailuresPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, query := range []string{"DELETE FROM shared.tenant_member_login_log WHERE tenant_id=$1", "DELETE FROM shared.tenant_member WHERE tenant_id=$1"} {
			if _, err := g.DB().Exec(context.Background(), query, tenantID); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	previous := verifyPortalLoginCaptcha
	verifyPortalLoginCaptcha = func(_ context.Context, id, answer string) error {
		if id == "" || answer == "" {
			return captcha.RequiredError()
		}
		if id != "captcha-ok" || answer != "abcde" {
			return captcha.InvalidError()
		}
		return nil
	}
	t.Cleanup(func() { verifyPortalLoginCaptcha = previous })

	clientFor := func() context.Context {
		id := snowflake.GenID()
		return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID(), ClientIP: fmt.Sprintf("198.19.%d.%d", id%250, id/250%250)})
	}
	attacker := clientFor()
	username, password := fmt.Sprintf("captcha_member_%d", snowflake.GenID()), "Captcha-Member-5148!"
	if err := NewMemberService().Create(attacker, &model.MemberCreateInput{Username: username, Password: password, Status: consts.StatusEnabled}); err != nil {
		t.Fatal(err)
	}
	login := func(ctx context.Context, password, captchaID, answer string) error {
		_, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: tenantID, Username: username, Password: password, CaptchaId: captchaID, CaptchaAnswer: answer})
		return err
	}
	code := func(err error) int { return gerror.Code(err).Code() }

	for attempt := 1; attempt <= 3; attempt++ {
		if err := login(attacker, "Wrong-Password-1!", "", ""); err == nil || code(err) == consts.CodeCaptchaRequired {
			t.Fatalf("failure %d must not ask for a captcha yet, got %v", attempt, err)
		}
	}
	if err := login(attacker, password, "", ""); err == nil || code(err) != consts.CodeCaptchaRequired {
		t.Fatalf("a missing captcha must be reported as captcha_required, got %v", err)
	}
	if err := login(attacker, password, "captcha-ok", "zzzzz"); err == nil || code(err) != consts.CodeCaptchaInvalid {
		t.Fatalf("a wrong captcha must be reported as captcha_invalid, got %v", err)
	}
	if err := login(attacker, password, "captcha-ok", "abcde"); err != nil {
		t.Fatalf("the right password with a valid captcha must sign in, got %v", err)
	}
	if err := login(clientFor(), password, "", ""); err != nil {
		t.Fatalf("another IP must sign in without a captcha, got %v", err)
	}
}
