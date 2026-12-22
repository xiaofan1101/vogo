package pgtest

import (
	"context"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

const (
	// lockWaitTimeout 是等另一方排到锁后面的最长时间。
	lockWaitTimeout = 10 * time.Second
	// lockWaitPollInterval 是查询锁等待情况的间隔。
	lockWaitPollInterval = 20 * time.Millisecond
)

// ContendWithHeldLocks 确定性地复现「先拿锁的一方还没提交，另一方已经开始」的并发交错：在一个事务里执行 hold
// 拿住锁并写入数据、先不提交，同时在另一个协程执行 contender；等 contender 排到锁后面（或者它没等锁就做完了）
// 再提交事务，返回 contender 的结果和 hold 事务的错误。
//
// 有行锁时 contender 等提交后读到 hold 写入的数据；锁被去掉时 contender 不等待，读到的是旧数据。contender 要用
// 调用方自己的上下文，不能用 hold 收到的事务上下文。两边看到的数据都要已经提交（例如用 NewTenant 建的租户），
// bizfixture.With 的事务里的数据 contender 看不到。
func ContendWithHeldLocks(ctx context.Context, hold func(ctx context.Context, tx gdb.TX) error, contender func() error) (contenderErr, err error) {
	done := make(chan struct{})
	started := false
	err = g.DB().Transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		if err := hold(txCtx, tx); err != nil {
			return err
		}
		holder, err := tx.GetValue("SELECT pg_backend_pid()")
		if err != nil {
			return err
		}
		started = true
		go func() {
			defer close(done)
			contenderErr = contender()
		}()
		// 轮询要用外层上下文、走另一个连接：在持锁的事务里查 pg_stat_activity 只会反复读到事务开始时的快照。
		return WaitForLockWaiter(ctx, holder.Int(), done)
	})
	if started {
		// hold 的事务已经结束，contender 不会再被它挡住。
		<-done
	}
	return contenderErr, err
}

// WaitForLockWaiter 等到有会话排在 holder 会话（pg_backend_pid）持有的锁后面，或者 done 先结束（请求没有等锁就做完了）。
// 要用不带事务的上下文调用，走另一个连接。
func WaitForLockWaiter(ctx context.Context, holder int, done <-chan struct{}) error {
	deadline := time.Now().Add(lockWaitTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-done:
			return nil
		default:
		}
		waiters, err := g.DB().GetValue(ctx, "SELECT count(*) FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))", holder)
		if err != nil {
			return err
		}
		if waiters.Int() > 0 {
			return nil
		}
		time.Sleep(lockWaitPollInterval)
	}
	return errors.New("the contender neither waited for the held locks nor finished")
}
