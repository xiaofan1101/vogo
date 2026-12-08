package runtime

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 租户把后台登录图形验证码设为「每次都要求」时，公开配置告诉登录页一打开就显示验证码；其他模式不显示。
func TestPublicConfigTellsTheLoginPageWhenCaptchaIsAlwaysRequiredPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	required := func() bool {
		t.Helper()
		config, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID})
		if err != nil {
			t.Fatal(err)
		}
		return config.LoginCaptchaRequired
	}
	if required() {
		t.Fatal("by default the login page must not show the captcha up front")
	}
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := systemconfig.Config().SaveSettings(tenantCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.AdminLoginCaptchaKey: systemconfig.LoginCaptchaAlways}}); err != nil {
		t.Fatal(err)
	}
	if !required() {
		t.Fatal("always mode must make the login page show the captcha up front")
	}
}
