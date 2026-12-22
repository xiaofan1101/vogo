// Package sqlobserve 让测试看到驱动发给 PostgreSQL 的每条语句。只给测试用：SQL 大数据量性能测试
// （hack/tools/sqlperf）借连库测试采集代码发出的 SQL。正式运行的服务不设置观察者，每条语句只多一次原子读。
// 单独成包是因为测试辅助包 pgtest 不能引用 pgmodel（pgmodel 自己的测试引用 pgtest）。
package sqlobserve

import (
	"context"
	"sync"
	"sync/atomic"
)

// Observer 收到一条语句（占位符已换成 $n）和它的参数。
type Observer func(ctx context.Context, sql string, args []any)

type entry struct {
	id       uint64
	observer Observer
}

var (
	mu      sync.Mutex
	nextID  uint64
	entries atomic.Pointer[[]entry]
)

// Add 再装一个观察者，返回卸下它的函数。几个观察者都由 Notify 直接调用、互不包装：采集记录器按调用栈判断语句是谁发的，
// 观察者之间套一层测试文件里的函数，记录器就会把业务语句当成测试语句。
func Add(observer Observer) (remove func()) {
	mu.Lock()
	defer mu.Unlock()
	nextID++
	id := nextID
	list := append(snapshot(), entry{id: id, observer: observer})
	entries.Store(&list)
	return func() {
		mu.Lock()
		defer mu.Unlock()
		kept := make([]entry, 0, len(snapshot()))
		for _, e := range snapshot() {
			if e.id != id {
				kept = append(kept, e)
			}
		}
		entries.Store(&kept)
	}
}

func snapshot() []entry {
	if list := entries.Load(); list != nil {
		return append([]entry(nil), *list...)
	}
	return nil
}

// Notify 由驱动在发出语句前调用，依次交给每个观察者。
func Notify(ctx context.Context, sql string, args []any) {
	if list := entries.Load(); list != nil && sql != "" {
		for _, e := range *list {
			e.observer(ctx, sql, args)
		}
	}
}
