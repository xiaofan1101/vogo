package config

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
)

// AdminLoginCaptchaModeTx 返回租户的后台登录图形验证码模式（security.login.captchaMode）；存了无效值时按默认的失败多次后要求。
func AdminLoginCaptchaModeTx(ctx context.Context, tx gdb.TX, tenantId string) string {
	mode := configSvc.RuntimeStringForTenantTx(ctx, tx, tenantId, AdminLoginCaptchaKey, LoginCaptchaAfterFailures)
	switch mode {
	case LoginCaptchaOff, LoginCaptchaAlways:
		return mode
	default:
		return LoginCaptchaAfterFailures
	}
}

var configSvc = New()
