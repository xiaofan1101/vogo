package configcenter

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testSnapshotKey(releaseID int64) clientSnapshotCacheKey {
	return clientSnapshotCacheKey{tenantID: "tenant-a", releaseID: releaseID, releaseKey: "key"}
}

// countingSnapshotRead 返回一个计数的读取函数，每次读取返回大小为 size 的快照。
func countingSnapshotRead(reads *atomic.Int32, size int) clientSnapshotReadFunc {
	return func() (configCenterSnapshot, int, error) {
		reads.Add(1)
		return configCenterSnapshot{"key": {Value: "value"}}, size, nil
	}
}

// 缓存按字节数和条目数两个上限淘汰最近最少使用的版本，超过字节上限的单个快照不缓存。
func TestClientSnapshotCacheEvictsLeastRecentlyUsedWithinLimits(t *testing.T) {
	cache := newClientSnapshotCache(10, 3)
	var reads atomic.Int32
	get := func(releaseID int64, size int) {
		t.Helper()
		if _, err := cache.get(context.Background(), testSnapshotKey(releaseID), countingSnapshotRead(&reads, size)); err != nil {
			t.Fatal(err)
		}
	}
	cached := func(releaseID int64) bool {
		before := reads.Load()
		get(releaseID, 1)
		return reads.Load() == before
	}

	get(1, 4)
	get(2, 4)
	get(1, 4) // 命中，1 成为最近使用
	get(3, 4) // 合计 12 字节超过 10，淘汰最久未用的 2
	if !cached(1) || !cached(3) {
		t.Fatal("recently used releases must stay cached")
	}
	if cached(2) {
		t.Fatal("the least recently used release must be evicted when the byte limit is exceeded")
	}
	// 再读 2 以 1 字节写回后合计 9 字节、3 个条目；第 4 个条目超过条目上限，淘汰最久未用的 1。
	get(4, 0)
	if cached(1) {
		t.Fatal("the least recently used release must be evicted when the entry limit is exceeded")
	}
	get(5, 11)
	if cached(5) {
		t.Fatal("a snapshot larger than the byte limit must not be cached")
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.bytes > cache.maxBytes || cache.order.Len() > cache.maxEntries || cache.order.Len() != len(cache.entries) {
		t.Fatalf("cache exceeds its limits: bytes=%d entries=%d list=%d", cache.bytes, len(cache.entries), cache.order.Len())
	}
}

// 一次发布后订阅它的客户端同时读取同一个新版本：并发未命中只读取、解码一次，其他请求共用结果。
func TestClientSnapshotCacheReadsOnceForConcurrentMisses(t *testing.T) {
	cache := newClientSnapshotCache(1<<20, 16)
	const readers = 50
	var (
		reads   atomic.Int32
		started = make(chan struct{})
		release = make(chan struct{})
		once    sync.Once
	)
	read := func() (configCenterSnapshot, int, error) {
		reads.Add(1)
		once.Do(func() { close(started) })
		<-release
		return configCenterSnapshot{"key": {Value: "value"}}, 10, nil
	}
	var wg sync.WaitGroup
	errs := make(chan error, readers)
	for range readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snapshot, err := cache.get(context.Background(), testSnapshotKey(1), read)
			if err == nil && snapshot["key"].Value != "value" {
				err = errors.New("unexpected snapshot")
			}
			errs <- err
		}()
	}
	<-started
	// 让其他读取者进入等待后再完成读取；来得晚的读取者直接命中缓存，同样不会再读。
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := reads.Load(); got != 1 {
		t.Fatalf("%d concurrent misses read the snapshot %d times, want once", readers, got)
	}
}

// 首个读取者失败或 panic 时，等待者在自己的事务里重新读取；失败结果不进缓存，下一次读取重新查库。
func TestClientSnapshotCacheWaitersElectOneReaderAfterAFailedLoad(t *testing.T) {
	for _, failure := range []string{"error", "panic"} {
		t.Run(failure, func(t *testing.T) {
			cache := newClientSnapshotCache(1<<20, 16)
			started, fail := make(chan struct{}), make(chan struct{})
			go func() {
				defer func() { _ = recover() }()
				_, _ = cache.get(context.Background(), testSnapshotKey(1), func() (configCenterSnapshot, int, error) {
					close(started)
					<-fail
					if failure == "panic" {
						panic("read exploded")
					}
					return nil, 0, errors.New("leader canceled")
				})
			}()
			<-started
			type result struct {
				snapshot configCenterSnapshot
				err      error
			}
			const waiters = 10
			var reads atomic.Int32
			results := make(chan result, waiters)
			for range waiters {
				go func() {
					snapshot, err := cache.get(context.Background(), testSnapshotKey(1), countingSnapshotRead(&reads, 1))
					results <- result{snapshot, err}
				}()
			}
			// 等待者都进入等待后，首个读取者再失败。
			time.Sleep(20 * time.Millisecond)
			close(fail)
			for range waiters {
				got := <-results
				if got.err != nil || got.snapshot["key"].Value != "value" {
					t.Fatalf("waiter after a failed load: snapshot=%v err=%v", got.snapshot, got.err)
				}
			}
			// 首个读取者失败后只由一个等待者再读一次，读到的结果写入缓存，之后的请求直接命中。
			if reads.Load() != 1 {
				t.Fatalf("waiters must elect one new reader after a failed load, got %d reads", reads.Load())
			}
			if _, err := cache.get(context.Background(), testSnapshotKey(1), countingSnapshotRead(&reads, 1)); err != nil || reads.Load() != 1 {
				t.Fatalf("the re-read result must be cached: reads=%d err=%v", reads.Load(), err)
			}
		})
	}
}

// 等待者自己的请求取消时立即返回，不等首个读取者。
func TestClientSnapshotCacheWaiterHonoursOwnCancellation(t *testing.T) {
	cache := newClientSnapshotCache(1<<20, 16)
	started, release := make(chan struct{}), make(chan struct{})
	go func() {
		_, _ = cache.get(context.Background(), testSnapshotKey(1), func() (configCenterSnapshot, int, error) {
			close(started)
			<-release
			return configCenterSnapshot{}, 1, nil
		})
	}()
	defer close(release)
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	var reads atomic.Int32
	if _, err := cache.get(ctx, testSnapshotKey(1), countingSnapshotRead(&reads, 1)); !errors.Is(err, context.DeadlineExceeded) || reads.Load() != 0 {
		t.Fatalf("a canceled waiter must return its own error without reading: reads=%d err=%v", reads.Load(), err)
	}
}
