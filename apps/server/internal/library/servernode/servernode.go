// Package servernode 是本 Server 进程在 public.server_node 里的身份：启动时领到 Snowflake 节点号后设置一次，
// 各模块按它更新自己那一行里的状态（例如加密模块上报本节点持有的本地主密钥）。
package servernode

import "sync"

// Identity 是一个 Server 进程：节点号会被后来的进程复用，按节点号加实例标识才能认出是不是同一个进程。
type Identity struct {
	NodeID     int64
	InstanceID string
}

var (
	mu      sync.RWMutex
	current Identity
	known   bool
)

// Set 记下本进程的身份；启动时领到节点号后调用。
func Set(identity Identity) {
	mu.Lock()
	defer mu.Unlock()
	current, known = identity, true
}

// Current 返回本进程的身份；还没领到节点号（例如单元测试）时 ok 为 false。
func Current() (identity Identity, ok bool) {
	mu.RLock()
	defer mu.RUnlock()
	return current, known
}
