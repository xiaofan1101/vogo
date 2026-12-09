package credential

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/safelog"
)

// verifyAttempt 是已登录账号核验自己的密码或动态码时的一次计数（修改密码、锁屏解锁、开关两步验证、敏感操作前的再次核验）。
// 先计数再核验，同时发很多请求也绕不过上限；核验没有输错（成功，或者因为与密码、动态码无关的原因失败）时，
// settle 退还这次计数：只有输错才占次数。
type verifyAttempt struct {
	ctx     context.Context
	entries []rateEntry
	failed  bool
}

// startVerifyAttempt 为一次核验计数；同一账号 5 分钟内输错满 CurrentPasswordAccountLimit 次（或同一 IP 每分钟超过
// currentPasswordIPLimit 次）后拒绝，提示「验证尝试过于频繁」。
func startVerifyAttempt(ctx context.Context, tenant, kind string, userId int64) (*verifyAttempt, error) {
	entries := rateEntries(ctx, tenant, kind, strconv.FormatInt(userId, 10), currentPasswordIPLimit, CurrentPasswordAccountLimit)
	if err := countAttempt(ctx, entries, "auth.verify_too_frequent"); err != nil {
		return nil, err
	}
	return &verifyAttempt{ctx: context.WithoutCancel(ctx), entries: entries}, nil
}

// CurrentPasswordRate 核对当前登录密码的各处（修改密码、锁屏解锁、关闭两步验证、敏感操作前的再次核验）共用一份计数，
// 持有会话的人不能借此爆破原密码。只有登录后才能触发，按账号计数不会被匿名请求利用，换 IP 也绕不过去。
func CurrentPasswordRate(ctx context.Context, tenant string, userId int64) (*verifyAttempt, error) {
	return startVerifyAttempt(ctx, tenant, "current-password", userId)
}

// fail 记下这次输错了密码或动态码，计数保留。
func (a *verifyAttempt) Fail() {
	a.failed = true
}

// settle 在核验结束时调用：没有输错就把这次计数退还；计数已经过期的不处理，不会减成负数。
func (a *verifyAttempt) Settle() {
	if a.failed {
		return
	}
	for _, entry := range a.entries {
		if _, err := g.Redis().Do(a.ctx, "EVAL", `if redis.call('EXISTS',KEYS[1])==1 then return redis.call('DECR',KEYS[1]) end;return 0`, 1, entry.redisKey()); err != nil {
			g.Log().Warningf(a.ctx, "退还核验计数失败 error=%s", safelog.DiagnosticError(err))
		}
	}
}
