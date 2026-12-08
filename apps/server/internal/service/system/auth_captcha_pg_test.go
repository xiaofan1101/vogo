package system

import (
	"context"
	"os"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/captcha"
	systemauth "vogo/internal/service/system/auth"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
)

const (
	testCaptchaID     = "captcha-ok"
	testCaptchaAnswer = "abcde"
)

// skipLoginCaptcha 让只验证失败锁定的测试不受图形验证码影响：校验总是通过。
func skipLoginCaptcha(t *testing.T) {
	t.Helper()
	replaceLoginCaptcha(t, func(context.Context, string, string) error { return nil })
}

// stubLoginCaptcha 用固定的验证码代替 Redis 中的验证码：没有提交返回 captcha_required，只有 testCaptchaID/testCaptchaAnswer 能通过。
// 验证码本身的生成、哈希存储、一次性和过期由 internal/security/captcha 的测试覆盖。
func stubLoginCaptcha(t *testing.T) {
	t.Helper()
	replaceLoginCaptcha(t, func(_ context.Context, id, answer string) error {
		if id == "" || answer == "" {
			return captcha.RequiredError()
		}
		if id != testCaptchaID || answer != testCaptchaAnswer {
			return captcha.InvalidError()
		}
		return nil
	})
}

func replaceLoginCaptcha(t *testing.T, verify func(context.Context, string, string) error) {
	t.Helper()
	previous := systemauth.VerifyLoginCaptcha
	systemauth.VerifyLoginCaptcha = verify
	t.Cleanup(func() { systemauth.VerifyLoginCaptcha = previous })
}

func requireCaptchaCode(t *testing.T, err error, code int, step string) {
	t.Helper()
	if err == nil || gerror.Code(err).Code() != code {
		t.Fatalf("%s: want error code %d, got %v", step, code, err)
	}
}

// 同一 IP 对同一账号输错 3 次后，正确密码也必须带验证码：不带返回 captcha_required，错的返回 captcha_invalid，
// 正确的验证码加正确密码可以登录；换一个 IP 不需要验证码。
func TestAdminLoginRequiresCaptchaAfterThreeFailuresPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	stubLoginCaptcha(t)
	const password = "Captcha-Login-7315!"
	tenantID := consts.DefaultTenantId
	username := createLoginTestUser(t, password, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true})
	attacker := bizfixture.LoginContextFromIP(tenantID)
	login := func(ctx context.Context, password, captchaID, answer string) error {
		_, err := systemauth.Auth().Login(ctx, model.LoginInput{TenantID: tenantID, Username: username, Password: password, CaptchaID: captchaID, CaptchaAnswer: answer})
		return err
	}

	for attempt := 1; attempt <= systemauth.LoginCaptchaFailureThreshold; attempt++ {
		if err := login(attacker, "Wrong-Password-1!", "", ""); err == nil || gerror.Code(err).Code() == consts.CodeCaptchaRequired {
			t.Fatalf("failure %d must not ask for a captcha yet, got %v", attempt, err)
		}
	}
	requireCaptchaCode(t, login(attacker, password, "", ""), consts.CodeCaptchaRequired, "missing captcha")
	requireCaptchaCode(t, login(attacker, password, testCaptchaID, "zzzzz"), consts.CodeCaptchaInvalid, "wrong captcha")
	if err := login(attacker, password, testCaptchaID, testCaptchaAnswer); err != nil {
		t.Fatalf("the right password with a valid captcha must sign in, got %v", err)
	}
	if err := login(bizfixture.LoginContextFromIP(tenantID), password, "", ""); err != nil {
		t.Fatalf("another IP must sign in without a captcha, got %v", err)
	}
}

// 同一 IP 换用户名试密码同样计数：在本租户内失败 3 次后，任何账号都要验证码。
func TestAdminLoginCaptchaCountsFailuresPerIPPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	stubLoginCaptcha(t)
	const password = "Captcha-Spray-4826!"
	tenantID := consts.DefaultTenantId
	sprayed := []string{
		createLoginTestUser(t, password, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true}),
		createLoginTestUser(t, password, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true}),
		createLoginTestUser(t, password, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true}),
	}
	target := createLoginTestUser(t, password, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true})
	sprayer := bizfixture.LoginContextFromIP(tenantID)
	for _, username := range sprayed {
		if _, err := systemauth.Auth().Login(sprayer, model.LoginInput{TenantID: tenantID, Username: username, Password: "Wrong-Password-1!"}); err == nil || gerror.Code(err).Code() == consts.CodeCaptchaRequired {
			t.Fatalf("a single failure per account must not ask for a captcha yet, got %v", err)
		}
	}
	_, err := systemauth.Auth().Login(sprayer, model.LoginInput{TenantID: tenantID, Username: target, Password: password})
	requireCaptchaCode(t, err, consts.CodeCaptchaRequired, "same IP, untouched account")
	if _, err := systemauth.Auth().Login(sprayer, model.LoginInput{TenantID: tenantID, Username: target, Password: password, CaptchaID: testCaptchaID, CaptchaAnswer: testCaptchaAnswer}); err != nil {
		t.Fatalf("a valid captcha must let the same IP sign in, got %v", err)
	}

}
