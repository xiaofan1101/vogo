package system

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
)

// adminUserLockedAt 判断管理员手动锁定是否仍然有效；手动锁定作用于整个账号。
func adminUserLockedAt(now time.Time, lockedUntil *gtime.Time) bool {
	return lockedUntil != nil && lockedUntil.Time.After(now)
}

// credentialFailureMessages 只有用户名或密码错误计入失败次数；锁定期间被拒绝的尝试、账号状态和服务故障不计入，
// 否则锁会被持续续上，服务故障时密码正确也会被锁。
var credentialFailureMessages = []string{loginCredentialFailureMessage, identityLoginFailureMessage}

// loginCredentialFailureMessage 本地密码错误时的提示，同时写入登录日志。
const loginCredentialFailureMessage = "用户名或密码错误"

// loginFailureLockedTx 判断这个 IP 是否因登录失败过多被暂停登录该账号。失败按“账号 + IP”从登录日志统计：
// 锁定时长内同一 IP 失败达到阈值即暂停，其他 IP 不受影响，匿名请求锁不住别人的账号。
// resetAt 是账号手动锁定的截止时间：已经过去时表示上次解除锁定的时间，之前的失败不再计入；
// 还没到时锁仍有效，不能把统计起点推到将来，否则锁定期间的失败都不计入，可以不受限地试密码。
func loginFailureLockedTx(ctx context.Context, tx gdb.TX, tenantId, username, ip string, resetAt *gtime.Time) (bool, error) {
	maxAttempts := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "security.login.maxFailedAttempts", 5)
	if maxAttempts <= 0 {
		return false, nil
	}
	lockMinutes := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "security.login.lockMinutes", 30)
	if lockMinutes <= 0 {
		lockMinutes = 30
	}
	windowStart := gtime.Now().Add(-time.Duration(lockMinutes) * time.Minute)
	if resetAt != nil && resetAt.Time.After(windowStart.Time) && !resetAt.Time.After(time.Now()) {
		windowStart = resetAt
	}
	failures, err := dao.SysLoginLog.Ctx(ctx).TX(tx).
		Where(do.SysLoginLog{TenantId: tenantId, Username: username, Ip: ip, Status: 2}).
		WhereIn("msg", credentialFailureMessages).
		Where("login_time >= ?", windowStart).
		Count()
	if err != nil {
		return false, err
	}
	return failures >= maxAttempts, nil
}
