package portalread

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct{ now time.Time }

func testReader(limits limits) (*reader, *fakeClock, *atomic.Value) {
	clock := &fakeClock{now: time.Unix(1_800_000_000, 0)}
	version := &atomic.Value{}
	version.Store("v1")
	r := newReader(limits)
	r.now = func() time.Time { return clock.now }
	r.version = func(context.Context, string) (string, bool) { return version.Load().(string), true }
	return r, clock, version
}

func defaultTestLimits() limits {
	return limits{ttl: time.Minute, bytes: 1 << 20, loads: 4, wait: 20 * time.Millisecond, timeout: time.Second}
}

func loadText(count *atomic.Int32, r *reader, text string) func(context.Context) (Loaded[string], error) {
	return func(ctx context.Context) (Loaded[string], error) {
		count.Add(1)
		version, ok := r.version(ctx, "nova")
		return Loaded[string]{Value: text, TenantID: "nova", Version: version, Cacheable: ok}, nil
	}
}

func TestReadReusesTheValueUntilItExpiresOrTheTenantChanges(t *testing.T) {
	r, clock, version := testReader(defaultTestLimits())
	var count atomic.Int32
	load := loadText(&count, r, "文档")
	read := func() {
		t.Helper()
		if value, err := readFrom(context.Background(), r, "detail", load); err != nil || value != "文档" {
			t.Fatalf("read = %q, %v", value, err)
		}
	}
	read()
	read()
	if count.Load() != 1 {
		t.Fatalf("loads = %d, want 1 while the value is fresh", count.Load())
	}
	version.Store("v2")
	read()
	if count.Load() != 2 {
		t.Fatalf("loads = %d, want a reload after the tenant content changed", count.Load())
	}
	clock.now = clock.now.Add(time.Minute)
	read()
	if count.Load() != 3 {
		t.Fatalf("loads = %d, want a reload after the value expired", count.Load())
	}
}

func TestReadDoesNotKeepValuesLoadedBeforeAChange(t *testing.T) {
	r, _, version := testReader(defaultTestLimits())
	var count atomic.Int32
	_, err := readFrom(context.Background(), r, "detail", func(ctx context.Context) (Loaded[string], error) {
		loaded, err := loadText(&count, r, "旧内容")(ctx)
		version.Store("v2") // 读到旧内容之后、放进缓存之前，后台保存了新内容。
		return loaded, err
	})
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := readFrom(context.Background(), r, "detail", loadText(&count, r, "新内容")); value != "新内容" {
		t.Fatalf("read = %q, want the content saved during the first load", value)
	}
}

func TestReadSharesOneLoadBetweenConcurrentVisitors(t *testing.T) {
	r, _, _ := testReader(defaultTestLimits())
	var count atomic.Int32
	release := make(chan struct{})
	var group sync.WaitGroup
	for range 50 {
		group.Go(func() {
			value, err := readFrom(context.Background(), r, "home", func(ctx context.Context) (Loaded[string], error) {
				<-release
				return loadText(&count, r, "首页")(ctx)
			})
			if err != nil || value != "首页" {
				t.Errorf("read = %q, %v", value, err)
			}
		})
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	group.Wait()
	if count.Load() != 1 {
		t.Fatalf("loads = %d, want one shared load", count.Load())
	}
}

func TestReadKeepsLoadingForOthersWhenOneVisitorLeaves(t *testing.T) {
	r, _, _ := testReader(defaultTestLimits())
	var count atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	load := func(ctx context.Context) (Loaded[string], error) {
		close(started)
		<-release
		if err := ctx.Err(); err != nil {
			return Loaded[string]{}, err
		}
		return loadText(&count, r, "首页")(ctx)
	}
	leaving, leave := context.WithCancel(context.Background())
	left := make(chan error, 1)
	go func() { _, err := readFrom(leaving, r, "home", load); left <- err }()
	<-started
	staying := make(chan string, 1)
	go func() { value, _ := readFrom(context.Background(), r, "home", load); staying <- value }()
	time.Sleep(20 * time.Millisecond)
	leave()
	if err := <-left; !errors.Is(err, context.Canceled) {
		t.Fatalf("leaving visitor error = %v", err)
	}
	close(release)
	if value := <-staying; value != "首页" {
		t.Fatalf("staying visitor got %q", value)
	}
}

func TestReadLimitsConcurrentLoadsAndRejectsTheRest(t *testing.T) {
	limits := defaultTestLimits()
	r, _, _ := testReader(limits)
	var running, peak, busy atomic.Int32
	release := make(chan struct{})
	var group sync.WaitGroup
	for range 30 {
		group.Go(func() {
			// 键为空：每次都要查库的请求（搜索），不能合并。
			_, err := readFrom(context.Background(), r, "", func(context.Context) (Loaded[string], error) {
				now := running.Add(1)
				for old := peak.Load(); now > old && !peak.CompareAndSwap(old, now); old = peak.Load() {
				}
				<-release
				running.Add(-1)
				return Loaded[string]{Value: "结果"}, nil
			})
			if errors.Is(err, ErrBusy) {
				busy.Add(1)
			} else if err != nil {
				t.Errorf("read error = %v", err)
			}
		})
	}
	time.Sleep(5 * limits.wait)
	close(release)
	group.Wait()
	if peak.Load() != int32(limits.loads) || busy.Load() != int32(30-limits.loads) {
		t.Fatalf("peak = %d, busy = %d, want %d loads and the rest rejected", peak.Load(), busy.Load(), limits.loads)
	}
	if _, err := readFrom(context.Background(), r, "", func(context.Context) (Loaded[string], error) { return Loaded[string]{}, nil }); err != nil {
		t.Fatalf("slots were not released: %v", err)
	}
}

func TestReadDoesNotCacheErrorsOrUncacheableValues(t *testing.T) {
	r, _, _ := testReader(defaultTestLimits())
	var count atomic.Int32
	failure := errors.New("database down")
	for range 2 {
		if _, err := readFrom(context.Background(), r, "detail", func(context.Context) (Loaded[string], error) {
			count.Add(1)
			return Loaded[string]{}, failure
		}); !errors.Is(err, failure) {
			t.Fatalf("read error = %v", err)
		}
		if _, err := readFrom(context.Background(), r, "partial", func(context.Context) (Loaded[string], error) {
			count.Add(1)
			return Loaded[string]{Value: "不完整", TenantID: "nova"}, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if count.Load() != 4 {
		t.Fatalf("loads = %d, want every read to load again", count.Load())
	}
}

func TestStoreDropsTheLeastRecentlyUsedValuesWhenFull(t *testing.T) {
	s := newStore(300)
	body := strings.Repeat("x", 80)
	for _, key := range []string{"a", "b", "c"} {
		s.put(key, entry{value: body, size: 100})
	}
	s.get("a")
	s.put("d", entry{value: body, size: 100})
	for key, want := range map[string]bool{"a": true, "b": false, "c": true, "d": true} {
		if _, ok := s.get(key); ok != want {
			t.Errorf("%s kept = %v, want %v", key, ok, want)
		}
	}
	s.put("a", entry{value: body, size: 50})
	if s.bytes != 250 {
		t.Errorf("bytes = %d after replacing a value, want 250", s.bytes)
	}
	s.put("huge", entry{value: body, size: 301})
	if _, ok := s.get("huge"); ok || s.bytes != 250 {
		t.Errorf("a value larger than the cache must not be kept or push others out")
	}
}

func TestReadTurnsAPanicIntoAnErrorAndReleasesTheSlot(t *testing.T) {
	limits := defaultTestLimits()
	limits.loads = 1
	r, _, _ := testReader(limits)
	if _, err := readFrom(context.Background(), r, "home", func(context.Context) (Loaded[string], error) { panic("bad row") }); err == nil {
		t.Fatal("a panic while loading must be reported as an error")
	}
	var count atomic.Int32
	if value, err := readFrom(context.Background(), r, "home", loadText(&count, r, "首页")); err != nil || value != "首页" {
		t.Fatalf("read after a panic = %q, %v", value, err)
	}
}

func TestVersionWatcherChecksOncePerIntervalAndSurvivesRedisFailures(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_800_000_000, 0)}
	var fetches atomic.Int32
	stored, available := "v1", true
	w := newVersionWatcher(func(context.Context, string) (string, bool) {
		fetches.Add(1)
		return stored, available
	})
	w.now = func() time.Time { return clock.now }
	expect := func(want string, wantOK bool, wantFetches int32) {
		t.Helper()
		if value, ok := w.current(context.Background(), "nova"); value != want || ok != wantOK || fetches.Load() != wantFetches {
			t.Fatalf("version = %q, %v after %d checks, want %q, %v after %d", value, ok, fetches.Load(), want, wantOK, wantFetches)
		}
	}
	available = false
	expect("", false, 1) // 从没核对到过版本，不能使用缓存。
	available = true
	expect("v1", true, 2)
	stored = "v2"
	expect("v1", true, 2) // 间隔内不再核对。
	clock.now = clock.now.Add(versionCheckInterval)
	expect("v2", true, 3)

	clock.now = clock.now.Add(versionCheckInterval)
	available = false
	expect("v2", true, 4) // Redis 断开时沿用上次的版本。
	available, stored = true, "v3"
	w.forget("nova") // 本进程刚保存过，立即核对。
	expect("v3", true, 5)
}
