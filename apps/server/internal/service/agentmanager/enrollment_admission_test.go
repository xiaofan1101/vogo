package agentmanager

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSourceRateLimiterIsSourceScopedAndResets(t *testing.T) {
	limiter := newSourceRateLimiter(time.Minute)
	now := time.Unix(1000, 0)
	if !limiter.Allow("192.0.2.1", 2, now) || !limiter.Allow("192.0.2.1", 2, now.Add(time.Second)) {
		t.Fatal("allowed requests were rejected")
	}
	if limiter.Allow("192.0.2.1", 2, now.Add(2*time.Second)) {
		t.Fatal("source exceeded the enrollment rate limit")
	}
	if !limiter.Allow("192.0.2.2", 2, now.Add(2*time.Second)) {
		t.Fatal("one source must not consume another source's allowance")
	}
	if !limiter.Allow("192.0.2.1", 2, now.Add(time.Minute)) {
		t.Fatal("source allowance did not reset after the window")
	}
}

func TestSourceRateLimiterBoundsUniqueSourceState(t *testing.T) {
	limiter := newSourceRateLimiter(time.Minute)
	now := time.Unix(1000, 0)
	for index := 0; index < maxRateLimitedSources; index++ {
		if !limiter.Allow(fmt.Sprintf("2001:db8::%x", index), 1, now) {
			t.Fatalf("source %d was rejected before reaching the state cap", index)
		}
	}
	if limiter.Allow("2001:db8::overflow", 1, now) {
		t.Fatal("a new source was admitted after the source-state cap")
	}
	if len(limiter.sources) > maxRateLimitedSources {
		t.Fatalf("source-state size=%d, max=%d", len(limiter.sources), maxRateLimitedSources)
	}
	if !limiter.Allow("2001:db8::after-window", 1, now.Add(time.Minute)) {
		t.Fatal("expired source state was not pruned for a new source")
	}
}

func TestEnrollmentSourceUsesRemoteAddressAndPendingQuotaIsSerialized(t *testing.T) {
	if got := enrollmentSourceIP("203.0.113.7:43123"); got != "203.0.113.7" {
		t.Fatalf("source IP = %q", got)
	}
	if got := enrollmentSourceIP("[2001:db8::7]:43123"); got != "2001:db8::7" {
		t.Fatalf("IPv6 source IP = %q", got)
	}
	sql := buildPendingEnrollmentCountSQL()
	for _, required := range []string{"agent_node", "status='pending'", "tenant_id=$1", "LIMIT"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("pending quota SQL is missing %q: %s", required, sql)
		}
	}
	if !strings.Contains(buildEnrollmentAdmissionLockKey("tenant-a"), "tenant-a") {
		t.Fatal("tenant-scoped enrollment lock key lost the tenant identity")
	}
}
