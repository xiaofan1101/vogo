package system

import (
	"context"
	"runtime"
	"time"
)

// passwordVerifyWait 等待密码校验名额的最长时间，超过后直接拒绝，不让请求在服务端堆积。
const passwordVerifyWait = 3 * time.Second

// 三类 bcrypt 各用一个名额池，互不争抢：管理员为他人设密码、会员门户自助设密码再多，也不会占满后台登录的名额。
var (
	// loginPasswordSlots 限制本进程同时进行的后台密码校验（本地登录、修改密码）。bcrypt 在持有账号行锁的事务里执行，
	// 并发不受限时大量请求会占满数据库连接池和 CPU；名额在开事务之前领取。
	loginPasswordSlots = newPasswordVerifySlots(runtime.NumCPU()*2, passwordVerifyWait)
	// managedPasswordSlots 限制管理员为他人设置密码（新建后台账号、重置密码、新建和重置会员）。名额比登录少，
	// 管理操作最多占用一半 CPU；名额在开事务之前领取，权限和目标检查在事务里先于哈希完成。
	managedPasswordSlots = newPasswordVerifySlots(max(2, runtime.NumCPU()/2), passwordVerifyWait)
	// memberPortalPasswordSlots 限制会员门户自助设置密码（注册、修改密码、补设密码），注册不需要登录，单独一个池。
	memberPortalPasswordSlots = newPasswordVerifySlots(max(2, runtime.NumCPU()), passwordVerifyWait)
)

// AcquireManagedPasswordSlot 管理员为他人设置密码前领取名额（会员模块用），返回的函数归还名额。
func AcquireManagedPasswordSlot(ctx context.Context) (func(), error) {
	return managedPasswordSlots.acquire(ctx)
}

// AcquireMemberPortalPasswordSlot 会员门户自助设置或核对密码前领取名额，返回的函数归还名额。
func AcquireMemberPortalPasswordSlot(ctx context.Context) (func(), error) {
	return memberPortalPasswordSlots.acquire(ctx)
}

type passwordVerifySlots struct {
	slots chan struct{}
	wait  time.Duration
}

func newPasswordVerifySlots(capacity int, wait time.Duration) *passwordVerifySlots {
	return &passwordVerifySlots{slots: make(chan struct{}, capacity), wait: wait}
}

// acquire 领取一个校验名额，返回的函数归还名额；名额用完且等待超时时提示稍后再试。
func (s *passwordVerifySlots) acquire(ctx context.Context) (func(), error) {
	timer := time.NewTimer(s.wait)
	defer timer.Stop()
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, nil
	case <-timer.C:
	case <-ctx.Done():
	}
	return nil, identityError("请求较多，请稍后再试")
}
