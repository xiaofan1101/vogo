package agentmanager

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"vogo/utility/snowflake"
)

// 按来源限流时 IPv6 按 /64 计数：同一 /64 的不同地址共用额度，别的 /64 不受影响。
func TestSourceRateSharesTheAllowanceWithinAnIPv6Slash64(t *testing.T) {
	ctx := context.Background()
	prefix := fmt.Sprintf("2001:db8:%x:%x", snowflake.GenID()%0xffff, time.Now().UnixNano()%0xffff)
	if !allowSourceRate(ctx, handshakeRateScope, prefix+"::1", 2) || !allowSourceRate(ctx, handshakeRateScope, prefix+"::2", 2) {
		t.Fatal("requests within the limit were rejected")
	}
	if allowSourceRate(ctx, handshakeRateScope, prefix+"::3", 2) {
		t.Fatal("another address in the same /64 must share the allowance")
	}
	if !allowSourceRate(ctx, enrollmentRateScope, prefix+"::3", 2) {
		t.Fatal("handshakes and enrollments must be counted separately")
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
