package encryption

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/safelog"
)

// rewrapLockKey 是全平台同时只跑一个重新加密任务的锁，值是持有者编号。
const rewrapLockKey = "vogo:encryption:rewrap:lock"

// 测试改成很小的值来验证续期。
var (
	// rewrapLockTTL 是锁的有效期：跑任务的进程崩溃后最多这么久，管理员就能重新开始。
	rewrapLockTTL = 120 * time.Second
	// rewrapLockRenewInterval 是续期间隔：有效期的四分之一，连续三次续不上才会过期。
	rewrapLockRenewInterval = 30 * time.Second
)

// 先核对持有者再续期、删除，两步合成一个脚本：分开做时，中间锁过期被别的节点拿走，这边会替别人续期或删掉别人的锁。
const (
	renewRewrapLockScript = `if redis.call('GET',KEYS[1])==ARGV[1] then return redis.call('PEXPIRE',KEYS[1],ARGV[2]) end
return 0`
	releaseRewrapLockScript = `if redis.call('GET',KEYS[1])==ARGV[1] then return redis.call('DEL',KEYS[1]) end
return 0`
)

// rewrapLock 是本次任务持有的锁。
type rewrapLock struct {
	owner string
	// renewedAt 是最近一次确认持有锁的时间（发出命令之前取，不会比 Redis 里的过期时间晚）。
	renewedAt time.Time
}

// acquireRewrapLock 取得重新加密任务的锁；已有任务在运行时返回 nil。
func acquireRewrapLock(ctx context.Context) (*rewrapLock, error) {
	lock := &rewrapLock{owner: nodeName() + ":" + rand.Text(), renewedAt: time.Now()}
	locked, err := g.Redis().Do(ctx, "SET", rewrapLockKey, lock.owner, "NX", "PX", rewrapLockTTL.Milliseconds())
	if err != nil || locked.IsNil() {
		return nil, err
	}
	return lock, nil
}

// rewrapLockHeld 返回现在有没有任务持有锁。
func rewrapLockHeld(ctx context.Context) (bool, error) {
	count, err := g.Redis().Do(ctx, "EXISTS", rewrapLockKey)
	return count.Int() > 0, err
}

// keep 在任务运行期间一直续期，返回任务要用的 ctx 和结束时放锁的函数。锁被别人拿走，或者 Redis 不可用到锁已过期时取消 ctx，
// 任务随之停下：这时别的节点可能已经开始新的一次。续期不依赖任务进度，扫描小表、等租户维护结束时锁也不会过期。
func (l *rewrapLock) keep(ctx context.Context) (taskCtx context.Context, release func()) {
	taskCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		ticker := time.NewTicker(rewrapLockRenewInterval)
		defer ticker.Stop()
		for {
			select {
			case <-taskCtx.Done():
				return
			case <-ticker.C:
				if !l.renew(taskCtx) {
					return
				}
			}
		}
	}()
	return taskCtx, func() {
		cancel()
		<-done
		if _, err := g.Redis().Do(ctx, "EVAL", releaseRewrapLockScript, 1, rewrapLockKey, l.owner); err != nil {
			g.Log().Warningf(ctx, "释放重新加密任务的锁失败，到期后自动释放 error=%s", safelog.DiagnosticError(err))
		}
	}
}

// renew 续期一次，返回锁是否还算自己的：Redis 临时出错时，锁没到期就还算，下一次再续。
func (l *rewrapLock) renew(ctx context.Context) bool {
	startedAt := time.Now()
	renewed, err := g.Redis().Do(ctx, "EVAL", renewRewrapLockScript, 1, rewrapLockKey, l.owner, rewrapLockTTL.Milliseconds())
	if err != nil {
		g.Log().Warningf(ctx, "重新加密任务续期锁失败 error=%s", safelog.DiagnosticError(err))
		return time.Since(l.renewedAt) < rewrapLockTTL-rewrapLockRenewInterval
	}
	if renewed.Int() == 0 {
		return false
	}
	l.renewedAt = startedAt
	return true
}
