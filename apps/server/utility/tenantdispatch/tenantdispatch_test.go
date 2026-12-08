package tenantdispatch

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"
	"time"
)

// 修复前投递按“轮”进行，一轮要等所有租户都发完才开始下一轮：一个租户的慢接收方拖慢所有租户。
// 现在 Start 只启动空闲的租户并立即返回；慢租户在跑时，下一次 Start 照常启动其他租户，但不会给它再启动一个。
func TestStartDoesNotWaitForASlowTenant(t *testing.T) {
	dispatcher := New("test", 2)
	release := make(chan struct{})
	var mu sync.Mutex
	runs := map[string]int{}
	run := func(_ context.Context, tenant string) error {
		mu.Lock()
		runs[tenant]++
		mu.Unlock()
		if tenant == "slow" {
			<-release
		}
		return nil
	}
	returned := make(chan struct{})
	go func() {
		dispatcher.Start(context.Background(), []string{"slow", "fast"}, run)
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("Start must return without waiting for the tenants it started")
	}
	// 等 fast 的第一次投递结束、名额归还后再开始下一轮。
	waitFor(t, func() bool {
		dispatcher.mu.Lock()
		defer dispatcher.mu.Unlock()
		_, running := dispatcher.running["fast"]
		return !running
	})
	started := dispatcher.Start(context.Background(), []string{"slow", "fast"}, run)
	if len(started) != 1 || started[0] != "fast" {
		t.Fatalf("the second round must start only the idle tenant, started %v", started)
	}
	close(release)
	dispatcher.Wait()
	if runs["slow"] != 1 || runs["fast"] != 2 {
		t.Fatalf("runs = %v, want slow once and fast twice", runs)
	}
}

// 名额用完时，下一次 Start 从上次停下的租户开始，名额长期被占满时后面的租户也能轮到。
func TestStartRotatesWhenSlotsAreFull(t *testing.T) {
	dispatcher := New("test", 1)
	var seen []string
	for range 3 {
		started := dispatcher.Start(context.Background(), []string{"a", "b", "c"}, func(context.Context, string) error { return nil })
		dispatcher.Wait()
		seen = append(seen, started...)
	}
	sort.Strings(seen)
	if len(seen) != 3 || seen[0] != "a" || seen[1] != "b" || seen[2] != "c" {
		t.Fatalf("three rounds with one slot must reach every tenant, started %v", seen)
	}
}

// 每个租户在自己的 goroutine 里运行，错误和 panic 都在这里接住，不能让进程退出，也不能卡住这个租户的名额。
func TestErrorsAndPanicsReleaseTheTenant(t *testing.T) {
	dispatcher := New("test", 2)
	dispatcher.Start(context.Background(), []string{"panicking", "failing"}, func(_ context.Context, tenant string) error {
		if tenant == "panicking" {
			panic("boom")
		}
		return errors.New("boom")
	})
	dispatcher.Wait()
	if started := dispatcher.Start(context.Background(), []string{"panicking", "failing"}, func(context.Context, string) error { return nil }); len(started) != 2 {
		t.Fatalf("tenants must be released after an error or panic, restarted %v", started)
	}
	dispatcher.Wait()
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
