package system

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemauth "vogo/internal/service/system/auth"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 后台登录图形验证码可以配置，与二次验证互不影响：默认失败多次后才要求；「每次都要求」时第一次登录就要；
// 「关闭」时失败多次也不要求（失败锁定和频率限制照常生效）。
func TestAdminLoginCaptchaModePostgres(t *testing.T) {
	stubLoginCaptcha(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const password = "Captcha-Mode-Pass-4!"
		hash, err := systemcredential.HashPassword(password)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Data(do.AdminUser{Password: hash, MustChangePassword: false}).Update(); err != nil {
			return err
		}
		username, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Value("username")
		if err != nil {
			return err
		}
		newIP := func() string {
			id := snowflake.GenID()
			return fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)
		}
		login := func(ip, password, captchaID, answer string) error {
			at := bizctx.WithValues(ctx, bizctx.Values{ClientIP: ip})
			_, err := systemauth.Auth().Login(at, model.LoginInput{TenantID: consts.DefaultTenantId, Username: username.String(), Password: password, CaptchaID: captchaID, CaptchaAnswer: answer})
			return err
		}
		setMode := func(mode string) error {
			return systemconfig.Config().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{TenantId: consts.DefaultTenantId, Key: systemconfig.AdminLoginCaptchaKey, Value: mode, Name: "后台登录图形验证码", Group: "security", Type: "select"})
		}

		if systemauth.AdminLoginCaptchaAlwaysTx(ctx, tx, consts.DefaultTenantId) {
			return fmt.Errorf("the default must ask for a captcha only after failures")
		}
		if err := login(newIP(), password, "", ""); err != nil {
			return fmt.Errorf("by default a first login must not need a captcha, got %v", err)
		}

		if err := setMode(systemconfig.LoginCaptchaAlways); err != nil {
			return err
		}
		if !systemauth.AdminLoginCaptchaAlwaysTx(ctx, tx, consts.DefaultTenantId) {
			return fmt.Errorf("the login page must be told to show the captcha from the start")
		}
		always := newIP()
		requireCaptchaCode(t, login(always, password, "", ""), consts.CodeCaptchaRequired, "always mode without a captcha")
		if err := login(always, password, testCaptchaID, testCaptchaAnswer); err != nil {
			return fmt.Errorf("always mode with a valid captcha must sign in, got %v", err)
		}

		if err := setMode(systemconfig.LoginCaptchaOff); err != nil {
			return err
		}
		off := newIP()
		for attempt := 1; attempt <= 3; attempt++ {
			requireCaptchaCode(t, login(off, "Wrong-Guess-1!", "", ""), consts.CodePasswordWrong, fmt.Sprintf("off mode failure %d", attempt))
		}
		if err := login(off, password, "", ""); err != nil {
			return fmt.Errorf("with the captcha off, 3 failures must not ask for one, got %v", err)
		}
		return nil
	})
}
