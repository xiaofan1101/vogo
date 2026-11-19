package system

import (
	"context"
	"runtime"
	"time"
)

// passwordVerifyWait 等待密码校验名额的最长时间，超过后直接拒绝，不让请求在服务端堆积。
const passwordVerifyWait = 3 * time.Second

// loginPasswordSlots 限制本进程同时进行的后台密码校验（本地登录、修改密码）。bcrypt 在持有账号行锁的事务里执行，
// 并发不受限时大量请求会占满数据库连接池和 CPU；名额在开事务之前领取。
var loginPasswordSlots = newPasswordVerifySlots(runtime.NumCPU()*2, passwordVerifyWait)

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
