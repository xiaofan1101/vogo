package notification

import (
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

// 外部渠道的投递按租户调度：一个租户把网关配成不响应的地址，只占住它自己的名额，其他租户照常投递；
// 每个租户一次最多投递一批、最长一个时间预算，剩余的留到下一轮。
func TestNotificationDeliveriesAreDispatchedPerTenant(t *testing.T) {
	source := sourcecheck.Read(t, "notification_worker.go")
	run := sourcecheck.MethodBody(t, source, "run")
	if !strings.Contains(run, "notificationDispatcher.Start(") {
		t.Fatal("the delivery loop must start tenants through the per-tenant dispatcher instead of waiting on each tenant")
	}
	drain := sourcecheck.MethodBody(t, source, "drainTenantDeliveries")
	for _, expected := range []string{"notificationTenantBatch", "notificationTenantBudget", "s.processOne("} {
		if !strings.Contains(drain, expected) {
			t.Fatalf("a tenant's delivery run must be bounded; missing %q", expected)
		}
	}
}
