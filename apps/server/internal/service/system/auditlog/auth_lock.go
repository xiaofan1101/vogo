package auditlog

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/security/clientip"
	systemconfig "vogo/internal/service/system/config"
)

// adminUserLockedAt 判断管理员手动锁定是否仍然有效；手动锁定作用于整个账号。
func AdminUserLockedAt(now time.Time, lockedUntil *gtime.Time) bool {
	return lockedUntil != nil && lockedUntil.Time.After(now)
}

// credentialFailureKeys 只有用户名或密码错误、二次验证码错误计入失败次数；锁定期间被拒绝的尝试、账号状态、
// 图形验证码错误和服务故障不计入，否则锁会被持续续上，服务故障时密码正确也会被锁。
var credentialFailureKeys = []string{LoginCredentialFailureKey, IdentityLoginFailureKey, LoginMfaFailureKey}

// loginCredentialFailureKey 本地密码错误时的提示，同时写入登录日志。
const LoginCredentialFailureKey = "auth.credentials_invalid"

// loginFailureLockedTx 判断这个 IP 是否因登录失败过多被暂停登录该账号。失败按“账号 + IP”从登录日志统计（IPv6 按 /64）：
// 锁定时长内同一 IP 失败达到阈值即暂停，其他 IP 不受影响，匿名请求锁不住别人的账号。
// resetAt 是账号的失败计数重置点（admin_user.login_failure_reset_at，由解除锁定、找回密码和平台重置租户管理员密码写入），之前的失败不再计入；
// 手动锁定的截止时间不参与计算，缩短或等待锁定过期都不会清空失败次数。重置点不会在将来，万一出现也不能把统计起点推到将来，
// 否则之后的失败都不计入，可以不受限地试密码。
func LoginFailureLockedTx(ctx context.Context, tx gdb.TX, tenantId, username, ip string, resetAt *gtime.Time) (bool, error) {
	maxAttempts := LoginFailureLockThresholdTx(ctx, tx, tenantId)
	if maxAttempts <= 0 {
		return false, nil
	}
	failures, err := AccountLoginFailuresTx(ctx, tx, tenantId, username, ip, resetAt)
	if err != nil {
		return false, err
	}
	return failures >= maxAttempts, nil
}

// LoginFailureLockThresholdTx 返回登录失败锁定次数（security.login.maxFailedAttempts），后台账号和会员共用；0 表示不锁定。
func LoginFailureLockThresholdTx(ctx context.Context, tx gdb.TX, tenantId string) int {
	return systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "security.login.maxFailedAttempts", 5)
}

// LoginFailureCountingStartTx 返回失败锁定的统计起点：锁定时长（security.login.lockMinutes）之前，且不早于账号的失败计数重置点。
// 重置点在将来时不采用，否则之后的失败都不计入，可以不受限地试密码。后台账号和会员共用这条规则。
func LoginFailureCountingStartTx(ctx context.Context, tx gdb.TX, tenantId string, resetAt *gtime.Time) *gtime.Time {
	windowStart := LoginFailureWindowStartTx(ctx, tx, tenantId)
	if resetAt != nil && resetAt.Time.After(windowStart.Time) && !resetAt.Time.After(time.Now()) {
		return resetAt
	}
	return windowStart
}

// accountLoginFailuresTx 统计锁定时长内这个 IP 对这个账号的失败次数，起点不早于账号的失败计数重置点（规则见 loginFailureLockedTx）。
func AccountLoginFailuresTx(ctx context.Context, tx gdb.TX, tenantId, username, ip string, resetAt *gtime.Time) (int, error) {
	windowStart := LoginFailureCountingStartTx(ctx, tx, tenantId, resetAt)
	return SameLoginSource(WhereLockCountingLoginFailures(dao.SysLoginLog.Ctx(ctx).TX(tx).
		Where(do.SysLoginLog{TenantId: tenantId, Username: username}), "", windowStart), ip).
		Count()
}

// loginFailureWindowStartTx 返回失败锁定统计窗口（security.login.lockMinutes）的起点。
func LoginFailureWindowStartTx(ctx context.Context, tx gdb.TX, tenantId string) *gtime.Time {
	lockMinutes := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "security.login.lockMinutes", 30)
	if lockMinutes <= 0 {
		lockMinutes = 30
	}
	return gtime.Now().Add(-time.Duration(lockMinutes) * time.Minute)
}

// whereLockCountingLoginFailures 限定为计入失败锁定的登录日志：windowStart 之后用户名或密码错误的失败登录。
// columnPrefix 是带点的表别名（如 "l."），无别名时传空串。锁定统计与删除、清空登录日志共用这一条件，
// 能删日志的人也不能把别人仍在计数的失败记录删掉来解除锁定。
func WhereLockCountingLoginFailures(query *gdb.Model, columnPrefix string, windowStart *gtime.Time) *gdb.Model {
	return query.Where(columnPrefix+"status", loginLogStatus(false)).
		WhereIn(columnPrefix+"msg", credentialFailureKeys).
		Where(columnPrefix+"login_time >= ?", windowStart)
}

// sameLoginSource 只统计同一来源的失败：IPv4 按完整地址，IPv6 按 /64，与登录限流一致。
// 登录日志记录完整 IP（varchar），IPv6 先确认是合法地址再转成 inet 比较，取不到客户端地址时记录的空串等值不会让查询报错。
// 这个条件只过滤失败窗口索引 (tenant_id, username, login_time) 已经圈定的记录，代价随该账号窗口内的失败次数增长。
func SameLoginSource(query *gdb.Model, ip string) *gdb.Model {
	if prefix, ok := clientip.IPv6Prefix(ip); ok {
		return query.Where("CASE WHEN pg_input_is_valid(ip, 'inet') THEN ip::inet <<= ?::cidr ELSE false END", prefix)
	}
	return query.Where("ip", ip)
}

const (
	LoginMfaFailureKey = "auth.login_mfa_code_wrong"
	// 登录日志里的说明。二次验证码错误计入登录失败锁定（见 credentialFailureKeys）。
	LoginMfaPendingKey = "auth.login_mfa_pending"
)

// identityLoginFailureKey 企业身份验证失败时写入登录日志的说明。
const IdentityLoginFailureKey = "auth.identity_login_failed"
