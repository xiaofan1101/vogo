package configcenter

import (
	"container/list"
	"context"
	"errors"
	"sync"
)

// 客户端读取按发布版本缓存解码后的快照。发布快照生成后不再修改，缓存键带上租户、发布 ID 和 releaseKey；
// 每次读取仍先在自己的租户事务里确认命中的版本仍是生效版本，缓存只省去读取和解码快照，不跳过授权和版本判断。
// 一次发布会唤醒订阅它的全部长轮询，客户端随即同时读取同一个新版本；缓存加上同版本只读一次，让这一波读取只解码一次。
const (
	// clientSnapshotCacheMaxBytes：缓存的快照按快照 JSON 字节数计重，合计上限。单个命名空间最多 configNamespaceMaxBytes（8 MiB），
	// 一个客户端配置最多涉及本地和共享两个命名空间，各有全量和灰度两个生效版本，共 4 个快照；8 倍单命名空间上限（64 MiB）
	// 在全部是满额快照时仍能同时容纳两组。常见命名空间只有几 KiB 到几百 KiB，可缓存数千个版本。解码后的内存与 JSON 字节数同一数量级。
	clientSnapshotCacheMaxBytes = 8 * configNamespaceMaxBytes
	// clientSnapshotCacheMaxEntries：缓存的版本数上限。大量很小的快照几乎不占字节额度，这里限制条目本身的开销；
	// 4096 个版本足够覆盖一个进程同时服务的活跃命名空间。
	clientSnapshotCacheMaxEntries = 4096
)

var clientSnapshots = newClientSnapshotCache(clientSnapshotCacheMaxBytes, clientSnapshotCacheMaxEntries)

var errClientSnapshotLoadInterrupted = errors.New("配置快照读取中断")

type clientSnapshotCacheKey struct {
	tenantID   string
	releaseID  int64
	releaseKey string
}

// clientSnapshotReadFunc 在调用方自己的租户事务里读取并解码快照，返回快照和计重用的 JSON 字节数。
type clientSnapshotReadFunc func() (configCenterSnapshot, int, error)

type clientSnapshotCacheEntry struct {
	key      clientSnapshotCacheKey
	snapshot configCenterSnapshot
	bytes    int
}

// clientSnapshotLoad 是一次进行中的读取，同一版本并发未命中的请求等它的结果，不各自读取和解码。
type clientSnapshotLoad struct {
	done     chan struct{}
	snapshot configCenterSnapshot
	err      error
}

// clientSnapshotCache 是按字节数和条目数限制的 LRU 缓存。
type clientSnapshotCache struct {
	maxBytes, maxEntries int

	mu      sync.Mutex
	bytes   int
	order   *list.List // 队首是最近使用的版本
	entries map[clientSnapshotCacheKey]*list.Element
	loading map[clientSnapshotCacheKey]*clientSnapshotLoad
}

func newClientSnapshotCache(maxBytes, maxEntries int) *clientSnapshotCache {
	return &clientSnapshotCache{
		maxBytes: maxBytes, maxEntries: maxEntries, order: list.New(),
		entries: make(map[clientSnapshotCacheKey]*list.Element), loading: make(map[clientSnapshotCacheKey]*clientSnapshotLoad),
	}
}

// get 返回版本的快照：命中缓存直接返回；同一版本已有读取在进行时等它的结果；否则调用 read 并写入缓存。
// 返回的快照由多个请求共用，调用方只能读取，不能修改。
func (c *clientSnapshotCache) get(ctx context.Context, key clientSnapshotCacheKey, read clientSnapshotReadFunc) (configCenterSnapshot, error) {
	c.mu.Lock()
	if element, ok := c.entries[key]; ok {
		c.order.MoveToFront(element)
		snapshot := element.Value.(*clientSnapshotCacheEntry).snapshot
		c.mu.Unlock()
		return snapshot, nil
	}
	if pending, ok := c.loading[key]; ok {
		c.mu.Unlock()
		return c.await(ctx, key, pending, read)
	}
	pending := &clientSnapshotLoad{done: make(chan struct{})}
	c.loading[key] = pending
	c.mu.Unlock()
	return c.fill(key, pending, read)
}

// fill 执行一次读取并把结果交给等待者；read 出错或 panic 时 done 同样关闭，等待者重新选出读取者（见 await），失败结果不进缓存。
func (c *clientSnapshotCache) fill(key clientSnapshotCacheKey, pending *clientSnapshotLoad, read clientSnapshotReadFunc) (configCenterSnapshot, error) {
	size := 0
	pending.err = errClientSnapshotLoadInterrupted
	defer func() {
		c.mu.Lock()
		delete(c.loading, key)
		if pending.err == nil {
			c.storeLocked(key, pending.snapshot, size)
		}
		c.mu.Unlock()
		close(pending.done)
	}()
	pending.snapshot, size, pending.err = read()
	return pending.snapshot, pending.err
}

// await 等待同一版本进行中的读取。首个读取者失败（例如它的客户端断开、事务被取消）时，不把别人的错误返回给自己的客户端，
// 而是重新走 get：等待者里选出一个新的读取者在自己的事务里再读一次，其余继续等它，读到的结果照常写入缓存。
// 发布后大量长轮询同时拉取同一版本时，首个读取者失败也只多读一次，而不是每个等待者各读一遍。
func (c *clientSnapshotCache) await(ctx context.Context, key clientSnapshotCacheKey, pending *clientSnapshotLoad, read clientSnapshotReadFunc) (configCenterSnapshot, error) {
	select {
	case <-pending.done:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if pending.err == nil {
		return pending.snapshot, nil
	}
	return c.get(ctx, key, read)
}

// storeLocked 写入缓存并按最近最少使用淘汰到上限以内；单个快照超过字节上限时不缓存。调用方持有 c.mu。
func (c *clientSnapshotCache) storeLocked(key clientSnapshotCacheKey, snapshot configCenterSnapshot, size int) {
	if size > c.maxBytes || c.maxEntries <= 0 {
		return
	}
	c.entries[key] = c.order.PushFront(&clientSnapshotCacheEntry{key: key, snapshot: snapshot, bytes: size})
	c.bytes += size
	for c.bytes > c.maxBytes || c.order.Len() > c.maxEntries {
		oldest := c.order.Back()
		entry := oldest.Value.(*clientSnapshotCacheEntry)
		c.order.Remove(oldest)
		delete(c.entries, entry.key)
		c.bytes -= entry.bytes
	}
}
