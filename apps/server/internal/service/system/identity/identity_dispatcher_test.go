package identity

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestIdentityDispatcherDoesNotWaitForSlowSources(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scanned := atomic.Bool{}
	started := make(chan identityCandidate, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runIdentityDispatcher(ctx, time.Millisecond, func(context.Context) ([]identityCandidate, error) {
			if scanned.Swap(true) {
				return nil, nil
			}
			return []identityCandidate{
				{TenantID: "slow", SourceID: 1, Deadline: time.Unix(1, 0)},
				{TenantID: "slow", SourceID: 2, Deadline: time.Unix(2, 0)},
				{TenantID: "slow", SourceID: 3, Deadline: time.Unix(3, 0)},
				{TenantID: "healthy", SourceID: 4, Deadline: time.Unix(4, 0)},
			}, nil
		}, func(ctx context.Context, c identityCandidate) error {
			started <- c
			if c.TenantID == "slow" {
				<-ctx.Done()
			}
			return nil
		})
	}()
	slow := 0
	for {
		select {
		case c := <-started:
			if c.TenantID == "healthy" {
				cancel()
				select {
				case <-done:
					return
				case <-time.After(time.Second):
					t.Fatal("workers did not stop")
				}
			}
			slow++
			if slow > identityTenantWorkers {
				t.Fatal("one tenant occupied the pool")
			}
		case <-time.After(time.Second):
			t.Fatal("healthy source blocked behind slow sources")
		}
	}
}

func TestIdentityDispatcherFreshnessPriorityAndBounds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scanned := atomic.Bool{}
	started := make(chan identityCandidate, 16)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runIdentityDispatcher(ctx, time.Millisecond, func(context.Context) ([]identityCandidate, error) {
			if scanned.Swap(true) {
				return nil, nil
			}
			var jobs []identityCandidate
			for i := 8; i > 0; i-- {
				jobs = append(jobs, identityCandidate{TenantID: string(rune('a' + i)), SourceID: int64(i), Deadline: time.Unix(int64(i), 0)})
			}
			return jobs, nil
		}, func(ctx context.Context, c identityCandidate) error { started <- c; <-ctx.Done(); return nil })
	}()
	seen := map[int64]bool{}
	for range identityWorkerCount {
		select {
		case c := <-started:
			seen[c.SourceID] = true
		case <-time.After(time.Second):
			t.Fatal("pool did not fill")
		}
	}
	for i := int64(1); i <= identityWorkerCount; i++ {
		if !seen[i] {
			t.Fatalf("freshness priority lost: %v", seen)
		}
	}
	select {
	case c := <-started:
		t.Fatalf("unbounded worker: %+v", c)
	case <-time.After(20 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not wait for workers")
	}
}
