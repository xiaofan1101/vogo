package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/security/captcha"
	systemservice "vogo/internal/service/system"
	systemauditlog "vogo/internal/service/system/auditlog"
)

// portalLoginFailureKey 是会员密码登录失败的提示，也是会员登录日志里计入验证码统计的失败原因。
const portalLoginFailureKey = "member.credentials_invalid"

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
	accountFailures, err := failures(do.TenantMemberLoginLog{TenantId: tenantId, Username: username, Success: false, Message: portalLoginFailureKey})
	if err != nil {
		return false, err
	}
	if accountFailures >= systemservice.LoginCaptchaFailureThreshold {
		return true, nil
	}
	if strings.TrimSpace(ip) == "" {
		return false, nil
	}
	ipFailures, err := failures(do.TenantMemberLoginLog{TenantId: tenantId, Success: false, Message: portalLoginFailureKey})
	if err != nil {
		return false, err
	}
	return ipFailures >= systemservice.LoginCaptchaFailureThreshold, nil
}

// portalLoginLockedKey 是失败锁定期间的提示，不计入失败次数（只有账号或密码错误、二次验证码错误计入），否则锁会被一直续上。
const portalLoginLockedKey = "member.too_many_failures"

// portalLoginFailureLockedTx 与后台登录相同的失败锁定规则（security.login.maxFailedAttempts、security.login.lockMinutes）：
// 锁定时长内同一 IP 对同一账号的账号或密码错误达到次数后，暂停这个 IP 登录这个账号；其他 IP 不受影响，匿名请求锁不住别人的账号。
// resetAt 是会员的失败计数重置点（找回密码、管理员重置密码时写入），之前的失败不再计入。不存在的账号同样计数，提示不能用来判断账号是否存在。
func portalLoginFailureLockedTx(ctx context.Context, tx gdb.TX, tenantId, username, ip string, resetAt *gtime.Time) (bool, error) {
	maxAttempts := systemauditlog.LoginFailureLockThresholdTx(ctx, tx, tenantId)
	if maxAttempts <= 0 {
		return false, nil
	}
	query := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).
		Where(do.TenantMemberLoginLog{TenantId: tenantId, Username: username, Success: false}).
		WhereIn(dao.TenantMemberLoginLog.Columns().Message, []string{portalLoginFailureKey, memberMfaFailureKey}).
		WhereGTE(dao.TenantMemberLoginLog.Columns().CreatedAt, systemauditlog.LoginFailureCountingStartTx(ctx, tx, tenantId, resetAt))
	failures, err := systemservice.WhereSameLoginSource(query, ip).Count()
	if err != nil {
		return false, err
	}
	return failures >= maxAttempts, nil
}

// checkPortalLoginCaptchaTx 需要验证码时校验并作废提交的验证码：没有提交返回 captcha_required，错误或过期返回 captcha_invalid。
func checkPortalLoginCaptchaTx(ctx context.Context, tx gdb.TX, tenantId, username, ip, captchaID, answer string) error {
	required, err := portalLoginCaptchaRequiredTx(ctx, tx, tenantId, username, ip)
	if err != nil || !required {
		return err
	}
	return verifyPortalLoginCaptcha(ctx, captchaID, answer)
}
