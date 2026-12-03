package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/security/captcha"
	systemservice "vogo/internal/service/system"
)

// portalLoginFailureMessage 是会员密码登录失败的提示，也是会员登录日志里计入验证码统计的失败原因。
const portalLoginFailureMessage = "账号或密码错误"

// verifyPortalLoginCaptcha 校验图形验证码，测试可替换。
var verifyPortalLoginCaptcha = captcha.Verify

// portalLoginCaptchaRequiredTx 与后台登录相同的规则：登录失败统计窗口（security.login.lockMinutes）内，
// 同一 IP 对同一账号或同一 IP 在本租户内的账号或密码错误达到 systemservice.LoginCaptchaFailureThreshold 次后要求验证码。
// 计数来自会员登录日志，不另设计数器；取不到客户端 IP 时只按账号 + 空 IP 统计。
func portalLoginCaptchaRequiredTx(ctx context.Context, tx gdb.TX, tenantId, username, ip string) (bool, error) {
	windowStart := systemservice.LoginFailureWindowStartTx(ctx, tx, tenantId)
	failures := func(where do.TenantMemberLoginLog) (int, error) {
		query := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Where(where).WhereGTE(dao.TenantMemberLoginLog.Columns().CreatedAt, windowStart)
		return systemservice.WhereSameLoginSource(query, ip).Count()
	}
	accountFailures, err := failures(do.TenantMemberLoginLog{TenantId: tenantId, Username: username, Success: false, Message: portalLoginFailureMessage})
	if err != nil {
		return false, err
	}
	if accountFailures >= systemservice.LoginCaptchaFailureThreshold {
		return true, nil
	}
	if strings.TrimSpace(ip) == "" {
		return false, nil
	}
	ipFailures, err := failures(do.TenantMemberLoginLog{TenantId: tenantId, Success: false, Message: portalLoginFailureMessage})
	if err != nil {
		return false, err
	}
	return ipFailures >= systemservice.LoginCaptchaFailureThreshold, nil
}

// checkPortalLoginCaptchaTx 需要验证码时校验并作废提交的验证码：没有提交返回 captcha_required，错误或过期返回 captcha_invalid。
func checkPortalLoginCaptchaTx(ctx context.Context, tx gdb.TX, tenantId, username, ip, captchaID, answer string) error {
	required, err := portalLoginCaptchaRequiredTx(ctx, tx, tenantId, username, ip)
	if err != nil || !required {
		return err
	}
	return verifyPortalLoginCaptcha(ctx, captchaID, answer)
}
