package ratelimit

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// localCounters 是 Redis 不可用时的本进程固定窗口计数，语义与 windowScript 一致：先检查全部计数，再一起加一。
//
// 计数按键的哈希分到 localShardCount 个分片，每个分片一把锁、最多 localMaxKeys/localShardCount 个键，
// 按 localPruneInterval 清理过期窗口。单次计数只锁本次涉及的分片（按序号升序加锁，不会死锁），开销与总键数无关。
//
// 每个“类别 + 维度”（scope）在每个分片里最多占 1/localScopeShareDivisor 的位置：匿名流量制造大量 IP 桶、网络桶或随机凭据时，
// 只会占满自己所在的 scope，后台账号、支付回调等其他 scope 的新主体仍然有位置单独计数。
//
// 某个 scope 的位置用完后，它的新主体不再单独占键，而是共用该 scope 的一个溢出计数，阈值是单个主体的
// localOverflowLimitFactor 倍：
//   - 不放行：满载正是攻击者制造大量不同 IP 桶时才会出现，放行会让之后新来的主体完全不受限；
//   - 不按单个主体的额度拒绝：攻击者用一个主体的流量就能占满共用计数，让所有新来源（包括窗口过期后被清理、
//     重新变成“新主体”的正常客户端）一律被拒；
//   - 只检查不计数的规则（开放接口的鉴权失败计数）在溢出位置上不据此拒绝：它的共用计数只要几十次失败就能占满，
//     会把全部新来源挡在门外；凭据本身的校验和其他计数照常生效。
//
// 代价是满载期间同一 scope 新来的主体合起来只有 localOverflowLimitFactor 个主体的额度，直到过期清理腾出位置（最多一个窗口）。
type localCounters struct {
	shards   [localShardCount]localShard
	shardMax int
	// scopeMax 是一个 scope 在每个分片里最多占的键数。
	scopeMax int

	// overflowMu 总是在分片锁之后获取。
	overflowMu sync.Mutex
	overflow   map[string]localWindow

	// pruneVisits 是清理时检查过的计数窗口总数，供测试断言清理开销按时间间隔、不随请求次数增长。
	pruneVisits atomic.Int64
}

type localShard struct {
	mu      sync.Mutex
	windows map[string]localWindow
	// scopeKeys 是分片里每个 scope 已占的键数。
	scopeKeys map[string]int
	nextPrune time.Time
}

type localWindow struct {
	count   int
	resetAt time.Time
	scope   string
}

// localSlot 是一条规则本次计数的位置：分片里的单独键，或同一 scope 共用的溢出计数。
type localSlot struct {
	shard    *localShard
	overflow bool
}

func newLocalCounters() *localCounters {
	c := &localCounters{overflow: make(map[string]localWindow)}
	c.setShardMax(localMaxKeys / localShardCount)
	for i := range c.shards {
		c.shards[i].windows = make(map[string]localWindow)
		c.shards[i].scopeKeys = make(map[string]int)
	}
	return c
}

// setShardMax 设定每个分片的容量，并按 localScopeShareDivisor 算出每个 scope 的份额（至少 1 个）。
func (c *localCounters) setShardMax(shardMax int) {
	c.shardMax = shardMax
	c.scopeMax = max(1, shardMax/localScopeShareDivisor)
}

func (c *localCounters) take(rules []rule, now time.Time, window time.Duration) Decision {
	shards := c.lockShards(rules, now)
	defer unlockShards(shards)
	slots, needsOverflow := c.resolve(rules)
	if needsOverflow {
		c.overflowMu.Lock()
		defer c.overflowMu.Unlock()
	}
	for i, r := range rules {
		if slots[i].overflow && r.checkOnly {
			continue
		}
		current, ok := c.window(slots[i], r)
		if ok && now.Before(current.resetAt) && current.count >= slotLimit(slots[i], r) {
			return Decision{RetryAfter: current.resetAt.Sub(now), Dimension: r.dimension}
		}
	}
	for i, r := range rules {
		if r.checkOnly {
			continue
		}
		current, ok := c.window(slots[i], r)
		if !ok || !now.Before(current.resetAt) {
			current = localWindow{resetAt: now.Add(window)}
		}
		current.count++
		c.store(slots[i], r, current)
	}
	return Decision{Allowed: true}
}

// lockShards 按分片序号升序锁住本次涉及的分片，并清理到期的分片。
func (c *localCounters) lockShards(rules []rule, now time.Time) []*localShard {
	indexes := make([]int, 0, len(rules))
	for _, r := range rules {
		indexes = append(indexes, shardIndex(r.key))
	}
	slices.Sort(indexes)
	indexes = slices.Compact(indexes)
	locked := make([]*localShard, 0, len(indexes))
	for _, index := range indexes {
		shard := &c.shards[index]
		shard.mu.Lock()
		if !now.Before(shard.nextPrune) {
			c.prune(shard, now)
		}
		locked = append(locked, shard)
	}
	return locked
}

func unlockShards(shards []*localShard) {
	for _, shard := range shards {
		shard.mu.Unlock()
	}
}

// slotLimit 是计数位置的阈值：单独的键按规则上限，scope 共用的溢出计数按 localOverflowLimitFactor 倍。
func slotLimit(slot localSlot, r rule) int {
	if slot.overflow {
		return r.limit * localOverflowLimitFactor
	}
	return r.limit
}

// resolve 为每条规则选定计数位置：表里已有的键、分片和 scope 份额都还有空位时的新键，或 scope 份额用完时的溢出计数。
// 只检查的规则不占新位置；份额用完时它落在溢出位置上，由 take 跳过。
func (c *localCounters) resolve(rules []rule) ([]localSlot, bool) {
	slots := make([]localSlot, len(rules))
	type pendingKey struct {
		shard *localShard
		scope string
	}
	var inserted []pendingKey
	needsOverflow := false
	for i, r := range rules {
		shard := &c.shards[shardIndex(r.key)]
		slots[i].shard = shard
		if _, tracked := shard.windows[r.key]; tracked {
			continue
		}
		shardPending, scopePending := 0, 0
		for _, p := range inserted {
			if p.shard == shard {
				shardPending++
				if p.scope == r.scope {
					scopePending++
				}
			}
		}
		if len(shard.windows)+shardPending < c.shardMax && shard.scopeKeys[r.scope]+scopePending < c.scopeMax {
			if !r.checkOnly {
				inserted = append(inserted, pendingKey{shard: shard, scope: r.scope})
			}
			continue
		}
		slots[i].overflow = true
		needsOverflow = true
	}
	return slots, needsOverflow
}

func (c *localCounters) window(slot localSlot, r rule) (localWindow, bool) {
	if slot.overflow {
		current, ok := c.overflow[r.scope]
		return current, ok
	}
	current, ok := slot.shard.windows[r.key]
	return current, ok
}

func (c *localCounters) store(slot localSlot, r rule, current localWindow) {
	if slot.overflow {
		c.overflow[r.scope] = current
		return
	}
	if _, tracked := slot.shard.windows[r.key]; !tracked {
		slot.shard.scopeKeys[r.scope]++
	}
	current.scope = r.scope
	slot.shard.windows[r.key] = current
}

// prune 清理分片里过期的窗口，并把下次清理推迟 localPruneInterval。
func (c *localCounters) prune(shard *localShard, now time.Time) {
	c.pruneVisits.Add(int64(len(shard.windows)))
	for key, current := range shard.windows {
		if !now.Before(current.resetAt) {
			delete(shard.windows, key)
			if shard.scopeKeys[current.scope]--; shard.scopeKeys[current.scope] <= 0 {
				delete(shard.scopeKeys, current.scope)
			}
		}
	}
	shard.nextPrune = now.Add(localPruneInterval)
}

// shardIndex 用 FNV-1a 把键分到分片；计数键本身已是哈希，分布均匀。
func shardIndex(key string) int {
	const (
		offset32 = 2166136261
		prime32  = 16777619
	)
	hash := uint32(offset32)
	for i := 0; i < len(key); i++ {
		hash ^= uint32(key[i])
		hash *= prime32
	}
	return int(hash % localShardCount)
}
