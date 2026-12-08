package system

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/security/captcha"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemconfig "vogo/internal/service/system/config"
)

// LoginCaptchaFailureThreshold 是登录失败锁定窗口（security.login.lockMinutes）内的失败次数：
// 同一 IP 对同一账号，或同一 IP 在本租户内失败达到这个次数后，本地密码登录必须提交图形验证码。
// 计数沿用登录失败锁定的记录（只算用户名或密码错误、二次验证码错误），不另设计数器。
const LoginCaptchaFailureThreshold = 3

// verifyLoginCaptcha 校验图形验证码，测试可替换。
var verifyLoginCaptcha = captcha.Verify

// loginCaptchaRequiredTx 判断这次本地密码登录是否需要图形验证码。
// 账号计数与失败锁定相同（起点不早于账号的失败计数重置点）；IP 计数不分账号，换用户名试密码同样会被要求验证码。
// 取不到客户端 IP 时不按 IP 统计，避免所有未知来源的请求共用一份计数。
func loginCaptchaRequiredTx(ctx context.Context, tx gdb.TX, tenantId, username, ip string, resetAt *gtime.Time) (bool, error) {
	switch systemconfig.AdminLoginCaptchaModeTx(ctx, tx, tenantId) {
	case systemconfig.LoginCaptchaOff:
		return false, nil
	case systemconfig.LoginCaptchaAlways:
		return true, nil
	}
	accountFailures, err := systemauditlog.AccountLoginFailuresTx(ctx, tx, tenantId, username, ip, resetAt)
	if err != nil {
		return false, err
	}
	if accountFailures >= LoginCaptchaFailureThreshold {
		return true, nil
	}
	if strings.TrimSpace(ip) == "" {
		return false, nil
	}
	ipFailures, err := systemauditlog.SameLoginSource(systemauditlog.WhereLockCountingLoginFailures(dao.SysLoginLog.Ctx(ctx).TX(tx).
		Where(do.SysLoginLog{TenantId: tenantId}), "", systemauditlog.LoginFailureWindowStartTx(ctx, tx, tenantId)), ip).
		Count()
	if err != nil {
		return false, err
	}
	return ipFailures >= LoginCaptchaFailureThreshold, nil
}

// AdminLoginCaptchaAlwaysTx 表示租户要求每次后台登录都填图形验证码，登录页据此一打开就显示验证码。
func AdminLoginCaptchaAlwaysTx(ctx context.Context, tx gdb.TX, tenantId string) bool {
	return systemconfig.AdminLoginCaptchaModeTx(ctx, tx, tenantId) == systemconfig.LoginCaptchaAlways
}

// checkLoginCaptchaTx 需要验证码时校验并作废提交的验证码：没有提交返回 captcha_required，错误或过期返回 captcha_invalid。
func checkLoginCaptchaTx(ctx context.Context, tx gdb.TX, tenantId, username, ip string, resetAt *gtime.Time, captchaID, answer string) error {
	required, err := loginCaptchaRequiredTx(ctx, tx, tenantId, username, ip, resetAt)
	if err != nil || !required {
		return err
	}
	return verifyLoginCaptcha(ctx, captchaID, answer)
}

// LoginFailureWindowStartTx 返回登录失败统计窗口（security.login.lockMinutes）的起点，会员登录的图形验证码也按这个窗口统计。
func LoginFailureWindowStartTx(ctx context.Context, tx gdb.TX, tenantId string) *gtime.Time {
	return systemauditlog.LoginFailureWindowStartTx(ctx, tx, tenantId)
}

// WhereSameLoginSource 只保留与 ip 同一来源的登录记录（IPv4 按完整地址，IPv6 按 /64），规则见 SameLoginSource。
func WhereSameLoginSource(query *gdb.Model, ip string) *gdb.Model {
	return systemauditlog.SameLoginSource(query, ip)
}
