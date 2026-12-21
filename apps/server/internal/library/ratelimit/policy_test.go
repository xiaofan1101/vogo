package ratelimit

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// routineAdminMinute 是一个管理员正常使用一分钟内发出的高频后台请求（方法 + 路由模板），按前端实际调用整理：
//   - 服务器监控开着自动刷新，每 5 秒请求 monitor/info 和 hosts/trend（views/monitor/server/index.vue），开了两个标签页；
//   - 打开监控概览三次，每次 4 个统计请求（views/monitor/overview/use-dashboard.ts）；
//   - 请求监控切换两次时间范围，每次 3 个统计请求（views/monitor/request/index.vue）；
//   - 文件管理翻页 20 次，每次同时取存储用量（views/system/attachment/index.vue），并点开 10 个文件，每次签名一次；
//   - 编辑角色数据权限，勾选 30 次部门，每次防抖后预览一次范围（views/system/role/data-permissions.vue）。
func routineAdminMinute() []string {
	var requests []string
	repeat := func(times int, keys ...string) {
		for range times {
			requests = append(requests, keys...)
		}
	}
	repeat(2*12, "GET /api/v1/admin/monitor/info", "GET /api/v1/admin/monitor/hosts/trend")
	repeat(3, "GET /api/v1/admin/monitor/overview", "GET /api/v1/admin/monitor/requests/trend",
		"GET /api/v1/admin/monitor/requests/modules", "GET /api/v1/admin/monitor/hosts/trend")
	repeat(2, "GET /api/v1/admin/monitor/requests/trend", "GET /api/v1/admin/monitor/requests/modules",
		"GET /api/v1/admin/monitor/requests/slow")
	repeat(20, "GET /api/v1/admin/attachment/list", "GET /api/v1/admin/attachment/usage")
	repeat(10, "GET /api/v1/admin/attachment/sign-url")
	repeat(30, "POST /api/v1/admin/role/scope-preview")
	return requests
}

// 正常使用页面不能被限流：同一租户十个管理员各自按 routineAdminMinute 使用一分钟，全部请求都要放行。
func TestRoutineAdminUsageStaysWithinLimits(t *testing.T) {
	counters := newLocalCounters()
	now := time.Unix(1_700_000_000, 0)
	for user := int64(1); user <= 10; user++ {
		subject := Subject{TenantID: "tenant_routine", UserID: user}
		for i, key := range routineAdminMinute() {
			method, route, _ := strings.Cut(key, " ")
			class := ClassFor(method, route)
			if decision := counters.take(rulesFor(class, subject), now, Window); !decision.Allowed {
				t.Fatalf("admin %d request %d (%s, class %s) was rejected by the %s limit", user, i, key, class, decision.Dimension)
			}
		}
	}
}

// 一次分片合并和一次普通上传都消耗一次整文件扫描额度，传输分片不消耗扫描额度。
func TestUploadScanQuota(t *testing.T) {
	counters := newLocalCounters()
	now := time.Unix(1_700_000_000, 0)
	subject := Subject{TenantID: "tenant_upload", UserID: 1}
	take := func(route string) Decision {
		return counters.take(rulesFor(ClassFor("POST", "/api/v1/admin/"+route), subject), now, Window)
	}
	routes := []string{"attachment/upload", "member/avatar/upload", "user/avatar/upload", "gallery/create", "attachment/chunk/merge"}
	for i := range 60 {
		if d := take(routes[i%len(routes)]); !d.Allowed {
			t.Fatalf("file %d: %+v", i, d)
		}
	}
	for _, route := range routes {
		if d := take(route); d.Allowed || d.Dimension != DimensionUser || d.RetryAfter <= 0 {
			t.Fatalf("%s: %+v", route, d)
		}
	}
	for range 600 {
		if d := take("attachment/chunk/upload"); !d.Allowed {
			t.Fatalf("chunk: %+v", d)
		}
	}
	if take("attachment/chunk/upload").Allowed {
		t.Fatal("chunk quota not enforced")
	}
	subject.UserID++
	if !take(routes[0]).Allowed {
		t.Fatal("separate users share a user quota")
	}
	subject.UserID--
	now = now.Add(Window)
	if !take(routes[0]).Allowed {
		t.Fatal("quota did not recover")
	}
}

// publicKey 任何人都拿得到：少数几个 IP 桶各自按单 IP 上限刷同一个公开凭据，不能占满这个凭据，
// 同一凭据从其他 IP 桶来的正常客户端仍然放行（读取配置和长轮询都一样）。
func TestPublicCredentialCannotBeExhaustedFromAFewIPs(t *testing.T) {
	for _, class := range []Class{ClassOpenAPI, ClassOpenStream} {
		counters := newLocalCounters()
		now := time.Unix(1_700_000_000, 0)
		const credential = "pub_0123456789abcdef0123456789abcdef"
		limits, _ := LimitsFor(class, CredentialPublic)
		for attacker := range 5 {
			subject := Subject{ClientIP: fmt.Sprintf("198.51.100.%d", attacker+1), CredentialKind: CredentialPublic, Credential: credential}
			for range limits.PerIP + 10 {
				counters.take(rulesFor(class, subject), now, Window)
			}
			if decision := counters.take(rulesFor(class, subject), now, Window); decision.Allowed || decision.Dimension != DimensionCredentialIP {
				t.Fatalf("%s: a flooding IP bucket must be stopped by its share of the credential, got %+v", class, decision)
			}
		}
		victim := Subject{ClientIP: "203.0.113.50", CredentialKind: CredentialPublic, Credential: credential}
		if decision := counters.take(rulesFor(class, victim), now, Window); !decision.Allowed {
			t.Fatalf("%s: five flooding IP buckets exhausted the public credential (%s limit)", class, decision.Dimension)
		}
	}
}

// 公开凭据的总额度仍然有界：要占满它需要 publicCredentialSources 个 IP 桶各自用满份额，之后凭据总额度生效。
func TestPublicCredentialTotalNeedsManySourcesToExhaust(t *testing.T) {
	counters := newLocalCounters()
	now := time.Unix(1_700_000_000, 0)
	const credential = "pub_fedcba9876543210fedcba9876543210"
	limits, _ := LimitsFor(ClassOpenAPI, CredentialPublic)
	sources := limits.PerCredential / limits.PerCredentialIP
	if sources < publicCredentialSources {
		t.Fatalf("the public credential total covers only %d full sources", sources)
	}
	for source := range sources {
		subject := Subject{ClientIP: fmt.Sprintf("2001:db8:%x::1", source), CredentialKind: CredentialPublic, Credential: credential}
		for request := range limits.PerCredentialIP {
			if decision := counters.take(rulesFor(ClassOpenAPI, subject), now, Window); !decision.Allowed {
				t.Fatalf("source %d request %d was rejected by the %s limit", source, request, decision.Dimension)
			}
		}
	}
	next := Subject{ClientIP: "203.0.113.77", CredentialKind: CredentialPublic, Credential: credential}
	if decision := counters.take(rulesFor(ClassOpenAPI, next), now, Window); decision.Allowed || decision.Dimension != DimensionCredential {
		t.Fatalf("the credential total must still apply once every share is used, got %+v", decision)
	}
}

// 早高峰同一出口 IP 下 150 人在一分钟内登录：每人打开登录页取一次登录方式、提交一次登录，都不能被限流。
func TestMorningLoginRushFromOneOfficeIPStaysWithinLimits(t *testing.T) {
	counters := newLocalCounters()
	now := time.Unix(1_700_000_000, 0)
	subject := Subject{ClientIP: "203.0.113.10"}
	for person := range 150 {
		for _, key := range []string{"GET /api/v1/admin/auth/identity/providers", "POST /api/v1/admin/auth/login"} {
			method, route, _ := strings.Cut(key, " ")
			if decision := counters.take(rulesFor(ClassFor(method, route), subject), now, Window); !decision.Allowed {
				t.Fatalf("person %d: %s was rejected by the %s limit", person, key, decision.Dimension)
			}
		}
	}
}

// 部门列表不分页、一次返回整棵部门树，开销随部门数增长，与组织单元、角色权限工作台一样按大结果只读计数。
// 修复前按普通读计数（每人每分钟 600 次），部门很多的租户里一个账号就能反复占用大量 CPU。
func TestDepartmentTreeIsCountedAsABulkRead(t *testing.T) {
	if class := ClassFor("GET", "/api/v1/admin/dept/list"); class != ClassAdminBulkRead {
		t.Fatalf("GET /api/v1/admin/dept/list class = %s, want %s", class, ClassAdminBulkRead)
	}
}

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
		ClassAdminUpload:      {60, 600},
		ClassAdminChunk:       {600, 6000},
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
