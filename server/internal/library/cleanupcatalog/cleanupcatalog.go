// Package cleanupcatalog 登记按保留期、过期或定时删除数据的清理任务，每项是「对全部租户运行一轮」的入口。
// 什么时候运行由各自的定时任务或后台循环决定，这里不调度；孤儿检查测试（internal/test/cleanupcheck）逐个运行登记的清理，
// 确认清理后孤儿巡检报不出孤儿。新增这类清理时在所在包的 init 里登记，并在那个测试里给它造跨保留期的父子数据。
package cleanupcatalog

import (
	"context"
	"sort"
	"sync"
)

// Cleanup 是一项登记的清理：Name 在全部清理里唯一，Run 对全部租户运行一轮。
type Cleanup struct {
	Name string
	Run  func(ctx context.Context) error
}

var (
	mu       sync.RWMutex
	cleanups = map[string]func(ctx context.Context) error{}
)

// Register 登记一项清理，由所在包的 init 调用。名称为空、重复或 run 为空时 panic：这是开发错误，启动时就要暴露。
func Register(name string, run func(ctx context.Context) error) {
	if name == "" || run == nil {
		panic("cleanupcatalog: cleanup name and run are required")
	}
	mu.Lock()
	defer mu.Unlock()
	if _, exists := cleanups[name]; exists {
		panic("cleanupcatalog: cleanup " + name + " is already registered")
	}
	cleanups[name] = run
}

// All 按名称排序返回已登记的清理。
func All() []Cleanup {
	mu.RLock()
	defer mu.RUnlock()
	result := make([]Cleanup, 0, len(cleanups))
	for name, run := range cleanups {
		result = append(result, Cleanup{Name: name, Run: run})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
