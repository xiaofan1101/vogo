package tenantslots

import (
	"errors"
	"testing"
)

// 一个租户占满本租户名额后，其他租户仍能使用剩余的全站名额；全站名额用完时所有租户都要等待。
func TestLimiterAppliesTenantAndGlobalLimits(t *testing.T) {
	limiter := New(3, 2)
	firstA, err := limiter.Acquire("tenant_a", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limiter.Acquire("tenant_a", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := limiter.Acquire("tenant_a", ""); !errors.Is(err, ErrTenantBusy) {
		t.Fatalf("a tenant beyond its limit must get ErrTenantBusy, got %v", err)
	}
	if _, err := limiter.Acquire("tenant_b", ""); err != nil {
		t.Fatalf("another tenant must still get a slot, got %v", err)
	}
	if _, err := limiter.Acquire("tenant_c", ""); !errors.Is(err, ErrGlobalBusy) {
		t.Fatalf("a request beyond the global limit must get ErrGlobalBusy, got %v", err)
	}
	firstA()
	if _, err := limiter.Acquire("tenant_c", ""); err != nil {
		t.Fatalf("a released slot must be available to any tenant, got %v", err)
	}
}

// 指定 owner 时同一 owner 同时只能占一个名额；释放函数重复调用只归还一次。
func TestLimiterAllowsOneSlotPerOwnerAndReleasesOnce(t *testing.T) {
	limiter := New(2, 2)
	release, err := limiter.Acquire("tenant_a", "tenant_a:1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limiter.Acquire("tenant_a", "tenant_a:1"); !errors.Is(err, ErrOwnerBusy) {
		t.Fatalf("the same owner must get ErrOwnerBusy, got %v", err)
	}
	if _, err := limiter.Acquire("tenant_a", "tenant_a:2"); err != nil {
		t.Fatal(err)
	}
	release()
	release()
	if _, err := limiter.Acquire("tenant_a", "tenant_a:1"); err != nil {
		t.Fatalf("the owner can start again after releasing, got %v", err)
	}
	if _, err := limiter.Acquire("tenant_b", ""); !errors.Is(err, ErrGlobalBusy) {
		t.Fatalf("releasing twice must not return two slots, got %v", err)
	}
	if len(limiter.tenants) != 1 || limiter.tenants["tenant_a"] != 2 || limiter.total != 2 {
		t.Fatalf("counters must match the slots in use, got total=%d tenants=%v", limiter.total, limiter.tenants)
	}
}
