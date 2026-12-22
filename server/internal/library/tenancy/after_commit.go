package tenancy

import (
	"context"
	"sync"
)

type afterCommitKey struct{}

// afterCommitHooks 收集请求事务提交成功后要执行的动作。committed 表示已经提交、开始执行：之后登记的动作
// （包括提交后动作里再登记的）立即执行。
type afterCommitHooks struct {
	mu        sync.Mutex
	committed bool
	actions   []func(context.Context)
}

// WithAfterCommitHooks 给请求上下文挂上提交后动作列表，返回执行这些动作的函数，由请求事务在提交成功后调用；
// 回滚时不调用，动作随之丢弃。每个事务单独挂一份：执行过的列表算已提交，下一个事务再用它，登记的动作会在提交前就执行。
func WithAfterCommitHooks(ctx context.Context) (context.Context, func(context.Context)) {
	hooks := &afterCommitHooks{}
	return context.WithValue(ctx, afterCommitKey{}, hooks), func(ctx context.Context) {
		hooks.mu.Lock()
		actions := hooks.actions
		hooks.actions = nil
		hooks.committed = true
		hooks.mu.Unlock()
		for _, action := range actions {
			action(ctx)
		}
	}
}

// AfterCommit 在请求事务提交成功后执行 action，例如清缓存：提交前清掉的缓存可能被并发读取用旧数据重新写回。
// 没有请求事务时（服务自己管理事务或已提交）立即执行。
func AfterCommit(ctx context.Context, action func(context.Context)) {
	if hooks, ok := ctx.Value(afterCommitKey{}).(*afterCommitHooks); ok {
		hooks.mu.Lock()
		if !hooks.committed {
			hooks.actions = append(hooks.actions, action)
			hooks.mu.Unlock()
			return
		}
		hooks.mu.Unlock()
	}
	action(ctx)
}
