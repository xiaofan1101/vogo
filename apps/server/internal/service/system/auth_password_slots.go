package system

import (
	"context"
	"runtime"
	"time"

	"vogo/internal/inputerror"
	"vogo/internal/utility/tenantslots"
)

// passwordVerifyWait 等待密码校验名额的最长时间，超过后直接拒绝，不让请求在服务端堆积。
const passwordVerifyWait = 3 * time.Second

// managedPasswordSlotRetry 按租户计数的名额没有排队通知，名额用完时按这个间隔重试，直到 passwordVerifyWait 用完。
// 一次 bcrypt 约几十毫秒，10ms 的间隔不会明显拉长等待，也不会空转占用 CPU。
const managedPasswordSlotRetry = 10 * time.Millisecond

// 管理员为他人设置密码的名额：全站最多占用一半 CPU；单个租户最多占全站名额的一半（至少 1 个），
// 一个租户批量建号或重置密码时，其他租户仍有名额。
var (
	managedPasswordTotal     = max(2, runtime.NumCPU()/2)
	managedPasswordPerTenant = max(1, managedPasswordTotal/2)
)

// 三类 bcrypt 各用一个名额池，互不争抢：管理员为他人设密码、会员门户自助设密码再多，也不会占满后台登录的名额。
var (
	// loginPasswordSlots 限制本进程同时进行的后台密码校验（本地登录、修改密码）。bcrypt 在持有账号行锁的事务里执行，
	// 并发不受限时大量请求会占满数据库连接池和 CPU；名额在开事务之前领取。
	loginPasswordSlots = newPasswordVerifySlots(runtime.NumCPU()*2, passwordVerifyWait)
	// managedPasswordSlots 限制管理员为他人设置密码（新建后台账号、重置密码、新建和重置会员），按租户和全站两级计数。
	// 名额只包住 bcrypt 本身：权限和目标检查、等待租户授权锁都不占名额，哈希也不在事务里进行。
	managedPasswordSlots = newTenantPasswordSlots(managedPasswordTotal, managedPasswordPerTenant, passwordVerifyWait)
	// memberPortalPasswordSlots 限制会员门户自助设置密码（注册、修改密码、补设密码），注册不需要登录，单独一个池。
	memberPortalPasswordSlots = newPasswordVerifySlots(max(2, runtime.NumCPU()), passwordVerifyWait)
)

// AcquireManagedPasswordSlot 管理员为他人设置密码时，在 bcrypt 之前为本租户领取名额（会员模块用），返回的函数归还名额。
// 名额只包住哈希本身：调用方不能持有事务，目标检查在哈希前后各自的短事务里完成。
func AcquireManagedPasswordSlot(ctx context.Context, tenantId string) (func(), error) {
	return managedPasswordSlots.acquire(ctx, tenantId)
}

// hashManagedPassword 在本租户的管理名额内执行 bcrypt。
func hashManagedPassword(ctx context.Context, tenantId, password string) (string, error) {
	release, err := managedPasswordSlots.acquire(ctx, tenantId)
	if err != nil {
		return "", err
	}
	defer release()
	return Auth().HashPassword(password)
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
	return nil, passwordSlotsBusyError()
}

// tenantPasswordSlots 按租户和全站两级限制同时进行的 bcrypt。
type tenantPasswordSlots struct {
	limiter *tenantslots.Limiter
	wait    time.Duration
}

func newTenantPasswordSlots(total, perTenant int, wait time.Duration) *tenantPasswordSlots {
	return &tenantPasswordSlots{limiter: tenantslots.New(total, perTenant), wait: wait}
}

// acquire 为租户领取一个名额；本租户或全站名额用完时按间隔重试，等待超时或请求取消时提示稍后再试。
func (s *tenantPasswordSlots) acquire(ctx context.Context, tenantId string) (func(), error) {
	deadline := time.NewTimer(s.wait)
	defer deadline.Stop()
	for {
		if release, err := s.limiter.Acquire(tenantId, ""); err == nil {
			return release, nil
		}
		retry := time.NewTimer(managedPasswordSlotRetry)
		select {
		case <-retry.C:
			continue
		case <-deadline.C:
		case <-ctx.Done():
		}
		retry.Stop()
		return nil, passwordSlotsBusyError()
	}
}

func passwordSlotsBusyError() error {
	return inputerror.Invalid("auth.too_many_requests")
}
