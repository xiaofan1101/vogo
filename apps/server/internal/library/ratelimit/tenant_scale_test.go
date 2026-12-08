package ratelimit

import (
	"strings"
	"testing"
	"time"
)

// adminRuleLimits 返回后台请求的账号和租户两级额度。
func adminRuleLimits(t *testing.T, class Class, subject Subject) (user, tenant int) {
	t.Helper()
	for _, r := range rulesFor(class, subject) {
		switch r.dimension {
		case DimensionUser:
			user = r.limit
		case DimensionTenant:
			tenant = r.limit
		}
	}
	return user, tenant
}

// 租户后台额度按租户倍率缩放：没有配置倍率时按 DefaultTenantScale，与原来写死的额度完全一致（账号额度 × 10，长连接 × 20）；
// 倍率为 50 时普通类别的租户额度是账号额度 × 50；账号额度不随倍率变化；超出范围的倍率按上下限计。
func TestTenantScaleMultipliesTheTenantLimit(t *testing.T) {
	original := map[Class][2]int{
		ClassAdminRead:        {600, 6000},
		ClassAdminWrite:       {120, 1200},
		ClassAdminCostlyRead:  {240, 2400},
		ClassAdminBulkRead:    {60, 600},
		ClassAdminUpload:      {600, 6000},
		ClassAdminCostlyWrite: {30, 300},
		ClassAdminStream:      {30, 600},
	}
	if len(original) != len(adminLimits) {
		t.Fatalf("every admin class must be covered, got %d of %d", len(original), len(adminLimits))
	}
	for class, want := range original {
		subject := Subject{TenantID: "tenant_scale", UserID: 1}
		for _, scale := range []int{0, -3, DefaultTenantScale} {
			subject.TenantScale = scale
			if user, tenant := adminRuleLimits(t, class, subject); user != want[0] || tenant != want[1] {
				t.Fatalf("%s scale %d: limits %d/%d, want the original %d/%d", class, scale, user, tenant, want[0], want[1])
			}
		}
		perScale := want[1] / DefaultTenantScale
		for _, tc := range []struct{ scale, effective int }{{1, 1}, {50, 50}, {MaxTenantScale, MaxTenantScale}, {MaxTenantScale + 1, MaxTenantScale}} {
			subject.TenantScale = tc.scale
			if user, tenant := adminRuleLimits(t, class, subject); user != want[0] || tenant != perScale*tc.effective {
				t.Fatalf("%s scale %d: limits %d/%d, want %d/%d", class, tc.scale, user, tenant, want[0], perScale*tc.effective)
			}
		}
		if class != ClassAdminStream && perScale != want[0] {
			t.Fatalf("%s: the tenant limit must be the account limit times the scale, got %d per scale unit", class, perScale)
		}
	}
}

// 五十个管理员同时正常使用：默认倍率下整个租户会被高成本只读的租户额度拒绝，平台把倍率调到 50 后全部放行。
func TestTenantScaleLetsALargeTenantWorkNormally(t *testing.T) {
	const admins = 50
	run := func(scale int) (Decision, bool) {
		counters := newLocalCounters()
		now := time.Unix(1_700_000_000, 0)
		for user := int64(1); user <= admins; user++ {
			subject := Subject{TenantID: "tenant_large", UserID: user, TenantScale: scale}
			for _, key := range routineAdminMinute() {
				method, route, _ := strings.Cut(key, " ")
				if decision := counters.take(rulesFor(ClassFor(method, route), subject), now, Window); !decision.Allowed {
					return decision, false
				}
			}
		}
		return Decision{Allowed: true}, true
	}
	if decision, ok := run(0); ok || decision.Dimension != DimensionTenant {
		t.Fatalf("fifty admins must exceed the default tenant limit, got %+v", decision)
	}
	if decision, ok := run(admins); !ok {
		t.Fatalf("with a scale of %d the tenant must not be rejected, got the %s limit", admins, decision.Dimension)
	}
}
