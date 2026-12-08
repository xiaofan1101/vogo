// Package tenantdispatch 让多个租户的后台投递互不等待：每个租户同一时间只有一个投递在跑，全站最多 limit 个同时进行。
// Start 只启动当前空闲的租户并立即返回，不等任何租户结束；一个租户的慢接收方只占住它自己的名额，
// 其他租户在下一次 Start 时照常开始。
package tenantdispatch

import (
	"context"
	"fmt"
	"sync"

	"github.com/gogf/gf/v2/frame/g"
)

// Dispatcher 记录正在投递的租户；零值不可用，用 New 创建。
type Dispatcher struct {
	mu      sync.Mutex
	name    string
	limit   int
	running map[string]struct{}
	next    int
	wg      sync.WaitGroup
}

// New 创建最多同时投递 limit 个租户的调度器，name 用于日志。
func New(name string, limit int) *Dispatcher {
	return &Dispatcher{name: name, limit: max(1, limit), running: make(map[string]struct{})}
}

// Start 依次为 tenantIDs 中当前没有投递在跑的租户启动 run，直到名额用完，返回本次启动的租户。
// 每次从上次停下的位置开始轮转，名额长期占满时排在后面的租户也能轮到。run 的错误和 panic 记录日志后丢弃，
// 不影响其他租户，也不会让这个租户的名额一直被占住。
func (d *Dispatcher) Start(ctx context.Context, tenantIDs []string, run func(context.Context, string) error) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	started := make([]string, 0, min(len(tenantIDs), d.limit))
	if len(tenantIDs) == 0 {
		return started
	}
	offset := d.next % len(tenantIDs)
	for index := range tenantIDs {
		if len(d.running) >= d.limit {
			d.next = offset + index
			return started
		}
		tenantID := tenantIDs[(offset+index)%len(tenantIDs)]
		if _, busy := d.running[tenantID]; busy {
			continue
		}
		d.running[tenantID] = struct{}{}
		started = append(started, tenantID)
		d.wg.Add(1)
		go d.run(ctx, tenantID, run)
	}
	d.next = 0
	return started
}

func (d *Dispatcher) run(ctx context.Context, tenantID string, run func(context.Context, string) error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			g.Log().Errorf(ctx, "租户后台投递发生 panic dispatcher=%s tenant=%s panic=%s", d.name, tenantID, fmt.Sprint(recovered))
		}
		d.mu.Lock()
		delete(d.running, tenantID)
		d.mu.Unlock()
		d.wg.Done()
	}()
	if err := run(ctx, tenantID); err != nil && ctx.Err() == nil {
		g.Log().Errorf(ctx, "租户后台投递失败 dispatcher=%s tenant=%s error=%s", d.name, tenantID, err.Error())
	}
}

// Wait 等待已启动的投递全部结束，供停机和测试使用。
func (d *Dispatcher) Wait() {
	d.wg.Wait()
}
