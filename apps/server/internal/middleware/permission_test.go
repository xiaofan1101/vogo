package middleware

import (
	"context"
	"net/http"
	"reflect"
	"sort"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	deleteddatav1 "vogo/api/admin/system/deleteddata/v1"
	recyclecatalog "vogo/internal/library/recyclecatalog"
)

func TestPermissionCodesForRoute(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/user/create")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/update")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/delete")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:delete"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/platform/package/status")
		t.Assert(ok, true)
		t.Assert(codes, []string{"tenant:package:edit"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/user/list")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/unlock")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:unlock"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/password-change-request")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:forcePasswordChange"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/lock")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:lock"})

		_, ok = permissionCodesForRoute(http.MethodPost, "/admin/account-lock/unlock")
		t.Assert(ok, false)
	})
}

func TestGeneratedPermissionRuleCanBeRegistered(t *testing.T) {
	key := "GET /admin/generated/example/list"
	delete(permissionRules, key)
	t.Cleanup(func() { delete(permissionRules, key) })

	registerPermissionRule(http.MethodGet, "/admin/generated/example/list", permissionRule{
		codes: []string{"generated:example:list"},
	})
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/generated/example/list")
	if !ok {
		t.Fatal("generated route permission rule was not registered")
	}
	if len(codes) != 1 || codes[0] != "generated:example:list" {
		t.Fatalf("unexpected permission codes: %#v", codes)
	}
}

func TestPermissionPathsSupportApiV1AdminPrefix(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		codes, ok := permissionCodesForRoute(http.MethodGet, "/api/v1/admin/user/list")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:list"})

		t.Assert(IsPermissionExemptRoute(http.MethodGet, "/api/v1/admin/user/info"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/api/v1/admin/menu/all"), true)
		t.Assert(isPlatformControlPath("/api/v1/admin/platform/tenant/list"), true)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/api/v1/admin/platform/tenant/list"), false)
	})
}

func TestPermissionCodesForExtendedRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, tc := range []struct {
			path string
			code string
		}{
			{"/admin/dept/status", "system:dept:edit"},
			{"/admin/role/members/add", "system:role:edit"},
			{"/admin/role/members/remove", "system:role:edit"},
			{"/admin/identity-source/delete", "system:identity-source:manage"},
			{"/admin/storage-config/create", "system:storage-config:edit"},
			{"/admin/storage-config/default", "system:storage-config:edit"},
			{"/admin/storage-config/delete", "system:storage-config:delete"},
			{"/admin/storage-config/test", "system:storage-config:test"},
			{"/admin/cron/log/confirm", "system:cron:log-retry"},
			{"/admin/menu/status", "system:menu:edit"},
			{"/admin/cms/doc/category/status", "cms:doc:edit"},
			{"/admin/member/level/status", "member:level:edit"},
			{"/admin/member/group/status", "member:group:edit"},
			{"/admin/member/menu/status", "member:menu:manage"},
			{"/admin/config-center/apps/status", "config-center:app:manage"},
			{"/admin/config-center/items/status", "config-center:item:edit"},
			{"/admin/agent-manager/configurations/status", "agent-manager:configuration:manage"},
			{"/admin/job-center/agent-configurations/status", "job-center:configuration:manage"},
		} {
			codes, ok := permissionCodesForRoute(http.MethodPost, tc.path)
			t.Assert(ok, true)
			t.AssertIN(tc.code, codes)
		}

		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/dict-type/create")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:dict-type:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/dict-type/update")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:dict-type:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/attachment/upload")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:upload"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/attachment/references")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/platform/gen/execute")
		t.Assert(ok, true)
		t.Assert(codes, []string{"dev:gen:execute"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/online/kick")
		t.Assert(ok, true)
		t.Assert(codes, []string{"security:online:kick"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/platform/commerce/order/batch-close")
		t.Assert(ok, true)
		t.Assert(codes, []string{"tenant:commerce:batch-close"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/platform/commerce/contract/batch-review")
		t.Assert(ok, true)
		t.Assert(codes, []string{"tenant:commerce:contract"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/platform/commerce/payment/channel-list")
		t.Assert(ok, true)
		t.Assert(codes, []string{"tenant:commerce:pay"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/attachment/sign-url")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/member/list")
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/create")
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/update")
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/avatar/upload")
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:add", "member:tenant-member:edit"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/member/level/list")
		t.Assert(ok, true)
		t.Assert(codes, []string{
			"member:level:list",
			"member:tenant-member:list",
			"member:tenant-member:add",
			"member:tenant-member:edit",
		})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cms/article/list")
		t.Assert(ok, true)
		t.Assert(codes, []string{"cms:article:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cms/site")
		t.Assert(ok, true)
		t.Assert(codes, []string{"cms:site:view"})
		for _, path := range []string{"/admin/cms/site/appearance", "/admin/cms/site/seo", "/admin/cms/site/section"} {
			codes, ok = permissionCodesForRoute(http.MethodPost, path)
			t.Assert(ok, true)
			t.Assert(codes, []string{"cms:site:edit"})
		}

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cron/log/list")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-list"})
		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cron/log/detail")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-list"})
		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/cron/log/retry")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-retry"})

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/cron-log/list")
		t.Assert(ok, false)

		// 迁移状态、存储状态已删除，不再有对应路由。
		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/migration/list")
		t.Assert(ok, false)
		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/storage")
		t.Assert(ok, false)

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/monitor/overview")
		t.Assert(ok, true)
		t.Assert(codes, []string{"monitor:overview:view"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/balance/adjust")
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:balance:adjust"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/export-task/create")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:export:create"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/sms/send")
		t.Assert(ok, true)
		t.Assert(codes, []string{"sms:send"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/cms/doc/update")
		t.Assert(ok, true)
		t.Assert(codes, []string{"cms:doc:edit"})
	})
}

func TestPlatformControlPathRequiresDefaultTenant(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isPlatformControlPath("/admin/platform/tenant/list"), true)
		t.Assert(isPlatformControlPath("/admin/platform/package/list"), true)
		t.Assert(isPlatformControlPath("/admin/platform/gen/list"), true)
		t.Assert(isPlatformControlPath("/admin/tenant/list"), false)
		t.Assert(isPlatformControlPath("/admin/tenant/package/list"), false)
		t.Assert(isPlatformControlPath("/admin/gen/list"), false)
		t.Assert(isPlatformControlPath("/admin/user/list"), false)

		t.Assert(canAccessPlatformControlPath("default", "/admin/platform/tenant/list"), true)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/admin/platform/tenant/list"), false)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/admin/platform/gen/list"), false)
		t.Assert(isPlatformControlPath("/admin/platform/agent-manager/environments"), true)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/admin/platform/agent-manager/environments"), false)
	})
}

func TestPlatformRuntimeEnvironmentRoutesReuseAgentManagerPermissions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, tc := range []struct {
			method string
			path   string
			code   string
		}{
			{http.MethodGet, "/admin/platform/agent-manager/tenants/options", "agent-manager:environment:list"},
			{http.MethodGet, "/admin/platform/agent-manager/environments", "agent-manager:environment:list"},
			{http.MethodPost, "/admin/platform/agent-manager/environments/create", "agent-manager:environment:manage"},
			{http.MethodPost, "/admin/platform/agent-manager/environments/status", "agent-manager:environment:manage"},
			{http.MethodPost, "/admin/platform/agent-manager/environments/delete", "agent-manager:environment:manage"},
		} {
			codes, ok := permissionCodesForRoute(tc.method, tc.path)
			t.Assert(ok, true)
			t.AssertIN(tc.code, codes)
		}
	})
}

func TestPermissionExemptRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(IsPermissionExemptRoute(http.MethodGet, "/admin/user/info"), true)
		t.Assert(IsPermissionExemptRoute(http.MethodGet, "/admin/menu/all"), true)
		// 字典选项是页面下拉框的公共数据，登录即可读取；字典管理接口仍需权限。
		t.Assert(IsPermissionExemptRoute(http.MethodGet, "/admin/dict-data/options"), true)
		t.Assert(IsPermissionExemptRoute(http.MethodGet, "/admin/dict-data/list"), false)
		t.Assert(IsPermissionExemptRoute(http.MethodGet, "/admin/auth/codes"), true)
		t.Assert(IsPermissionExemptRoute(http.MethodPost, "/admin/auth/logout"), true)
		t.Assert(IsPermissionExemptRoute(http.MethodPost, "/admin/auth/unlock"), true)
		t.Assert(IsPermissionExemptRoute(http.MethodPost, "/admin/user/change-password"), true)
		t.Assert(IsPermissionExemptRoute(http.MethodGet, "/admin/user/list"), false)
	})
}

func TestProtectedRouteRequiresPermissionRule(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(requiresPermissionRule(http.MethodGet, "/admin/user/list"), true)
		t.Assert(requiresPermissionRule(http.MethodPost, "/admin/auth/logout"), false)
		t.Assert(requiresPermissionRule(http.MethodGet, "/admin/user/info"), false)
		t.Assert(requiresPermissionRule(http.MethodGet, "/admin/not-registered"), true)
	})
}

func TestForcePasswordChangeExemptRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/admin/user/info"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/admin/menu/all"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/admin/auth/codes"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodPost, "/admin/auth/logout"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodPost, "/admin/auth/unlock"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodPost, "/admin/user/change-password"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/admin/user/list"), false)
	})
}

// 重置他人二次验证需要按钮权限；自己的二次验证管理不需要菜单权限，只要登录即可。
func TestUserMfaRoutePermissions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/user/mfa/reset")
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:resetMfa"})
		t.Assert(requiresPermissionRule(http.MethodPost, "/admin/user/mfa/reset"), true)
		for _, route := range [][2]string{
			{http.MethodGet, "/admin/user/mfa"},
			{http.MethodPost, "/admin/user/mfa/setup"},
			{http.MethodPost, "/admin/user/mfa/enable"},
			{http.MethodPost, "/admin/user/mfa/disable"},
			{http.MethodPost, "/admin/user/mfa/recovery-codes"},
		} {
			t.Assert(IsPermissionExemptRoute(route[0], route[1]), true)
		}
	})
}

// 租户要求二次验证而账号尚未绑定时，只放行页面初始化、退出和绑定二次验证所需的接口，关闭、重置和其他业务接口都被拦截。
func TestMfaSetupExemptRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isMfaSetupExemptRoute(http.MethodGet, "/admin/user/info"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodGet, "/admin/menu/all"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/auth/logout"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodGet, "/admin/user/mfa"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/setup"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/enable"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/disable"), false)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/recovery-codes"), false)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/reset"), false)
		t.Assert(isMfaSetupExemptRoute(http.MethodGet, "/admin/user/list"), false)
	})
}

// 修复前环境和集群的增删改要求“管理配置应用”（config-center:app:manage），而菜单和权限目录把它们写在
// “管理环境集群及命名空间”（config-center:namespace:manage）名下：管理员照着菜单授权会判断错谁能改环境审批策略。
func TestConfigCenterEnvironmentAndClusterRoutesUseTheNamespaceManagePermission(t *testing.T) {
	for _, route := range []string{
		"/admin/config-center/environments/create", "/admin/config-center/environments/delete",
		"/admin/config-center/clusters/create", "/admin/config-center/clusters/delete",
	} {
		codes, ok := permissionCodesForRoute("POST", route)
		if !ok || len(codes) != 1 || codes[0] != "config-center:namespace:manage" {
			t.Errorf("%s must require config-center:namespace:manage, got %v", route, codes)
		}
	}
}

// 强制改密页面要先读取个人资料判断是否由企业目录管理密码，这个只读接口不能被强制改密拦截。
func TestForcePasswordChangeAllowsReadingOwnProfile(t *testing.T) {
	if !isForcePasswordChangeExemptRoute("GET", "/admin/user/profile") {
		t.Fatal("GET /admin/user/profile must stay reachable while a password change is required")
	}
}

func TestJobCenterPermissionMatrix(t *testing.T) {
	cases := []struct {
		method string
		path   string
		codes  []string
	}{
		{http.MethodGet, "/admin/job-center/overview", []string{"job-center:overview:view"}},
		{http.MethodGet, "/admin/job-center/agent-configurations", []string{"job-center:configuration:list"}},
		{http.MethodPost, "/admin/job-center/agent-configurations/update", []string{"job-center:configuration:manage"}},
		{http.MethodGet, "/admin/agent-manager/environments", []string{"agent-manager:environment:list"}},
		{http.MethodGet, "/admin/agent-manager/nodes", []string{"agent-manager:node:list", "agent-manager:diagnostic:list"}},
		{http.MethodPost, "/admin/agent-manager/nodes/delete", []string{"agent-manager:node:delete"}},
		{http.MethodGet, "/admin/agent-manager/configurations", []string{"agent-manager:configuration:list", "agent-manager:configuration:manage", "agent-manager:configuration:package"}},
		{http.MethodPost, "/admin/agent-manager/configurations/package", []string{"agent-manager:configuration:package"}},
		{http.MethodPost, "/admin/agent-manager/nodes/approve", []string{"agent-manager:node:approve"}},
		{http.MethodGet, "/admin/agent-manager/certificate-authorities", []string{"agent-manager:configuration:list", "agent-manager:configuration:manage", "agent-manager:ca:manage"}},
		{http.MethodGet, "/admin/agent-manager/diagnostics", []string{"agent-manager:diagnostic:list"}},
		{http.MethodGet, "/admin/job-center/jobs", []string{"job-center:job:list"}},
		{http.MethodGet, "/admin/job-center/jobs/detail", []string{"job-center:job:edit"}},
		{http.MethodPost, "/admin/job-center/jobs/trigger", []string{"job-center:job:trigger"}},
		{http.MethodGet, "/admin/job-center/executions", []string{"job-center:execution:list"}},
		{http.MethodGet, "/admin/job-center/executions/shard-attempts", []string{"job-center:execution:list"}},
		{http.MethodPost, "/admin/job-center/executions/cancel", []string{"job-center:execution:cancel"}},
		{http.MethodGet, "/admin/job-center/alert-rules", []string{"job-center:alert:list"}},
		{http.MethodPost, "/admin/job-center/alert-rules/create", []string{"job-center:alert:manage"}},
		{http.MethodGet, "/admin/job-center/alert-events", []string{"job-center:alert:list"}},
		{http.MethodPost, "/admin/job-center/alert-events/retry", []string{"job-center:alert:manage"}},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			codes, ok := permissionCodesForRoute(tc.method, tc.path)
			if !ok {
				t.Fatalf("permission rule is missing")
			}
			if len(codes) != len(tc.codes) {
				t.Fatalf("unexpected codes: %#v", codes)
			}
			for index := range tc.codes {
				if codes[index] != tc.codes[index] {
					t.Fatalf("unexpected codes: %#v", codes)
				}
			}
		})
	}
}

func TestJobOptionsAllowAnyConsumerListPermission(t *testing.T) {
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/job-center/jobs/options")
	if !ok {
		t.Fatal("job options permission rule is missing")
	}
	want := []string{"job-center:job:list", "job-center:execution:list", "job-center:alert:list"}
	if len(codes) != len(want) {
		t.Fatalf("job options permissions = %#v", codes)
	}
	for index := range want {
		if codes[index] != want[index] {
			t.Fatalf("job options permissions = %#v", codes)
		}
	}
}

func TestRuntimeEnvironmentOptionsAllowEveryPageConsumer(t *testing.T) {
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/agent-manager/environments/options")
	if !ok {
		t.Fatal("runtime environment options permission rule is missing")
	}
	for _, expected := range []string{
		"agent-manager:environment:list", "agent-manager:node:list",
		"agent-manager:configuration:list", "agent-manager:configuration:manage",
		"agent-manager:configuration:package", "agent-manager:ca:manage", "agent-manager:diagnostic:list",
	} {
		found := false
		for _, code := range codes {
			if code == expected {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("runtime environment options permissions missing %q: %#v", expected, codes)
		}
	}
}

func TestTaskEnvironmentOptionsAllowConfigurationAndJobConsumers(t *testing.T) {
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/job-center/environments/options")
	if !ok {
		t.Fatal("Task environment options permission rule is missing")
	}
	for _, expected := range []string{
		"job-center:configuration:list", "job-center:job:list", "job-center:job:add", "job-center:job:edit",
	} {
		found := false
		for _, code := range codes {
			found = found || code == expected
		}
		if !found {
			t.Fatalf("Task environment options permissions missing %q: %#v", expected, codes)
		}
	}
}

func TestJobCenterIsTenantScopedInsteadOfPlatformOnly(t *testing.T) {
	if isPlatformControlPath("/admin/job-center/jobs") {
		t.Fatal("job center must be available to authorized ordinary tenants")
	}
	if !canAccessPlatformControlPath("tenant_a", "/admin/job-center/jobs") {
		t.Fatal("ordinary tenants must be allowed through the platform path gate")
	}
}

// 数据导出的三个接口各自校验对应权限码：查看列表、创建导出、下载文件。
func TestDataExportRoutesRequireTheirPermissionCodes(t *testing.T) {
	cases := []struct {
		method, path string
		want         []string
	}{
		{http.MethodGet, "/api/v1/admin/data-export/list", []string{"system:data-export:list"}},
		{http.MethodPost, "/api/v1/admin/data-export/create", []string{"system:data-export:create"}},
		{http.MethodGet, "/api/v1/admin/data-export/download", []string{"system:data-export:download"}},
	}
	for _, tc := range cases {
		codes, ok := permissionCodesForRoute(tc.method, tc.path)
		if !ok || !reflect.DeepEqual(codes, tc.want) {
			t.Fatalf("%s %s codes=%v ok=%v, want %v", tc.method, tc.path, codes, ok, tc.want)
		}
		if IsPermissionExemptRoute(tc.method, tc.path) {
			t.Fatalf("%s %s must not skip the permission check", tc.method, tc.path)
		}
	}
}

// 已过期、宽限期的租户只读，但仍能创建数据导出把自己的数据带走；下载是 GET，本来就不受只读限制。
func TestReadOnlyTenantsCanStillCreateDataExports(t *testing.T) {
	for _, path := range []string{"/api/v1/admin/data-export/create", "/admin/data-export/create/"} {
		if !allowedWhileReadOnly(http.MethodPost, path) {
			t.Fatalf("POST %s must be allowed while the tenant is read-only", path)
		}
	}
	if allowedWhileReadOnly(http.MethodPut, "/api/v1/admin/data-export/create") {
		t.Fatal("only POST create is whitelisted while read-only")
	}
}

func TestDeletedDataRoutePermissionCatalogMatchesResources(t *testing.T) {
	for _, test := range []struct{ method, path, action string }{
		{"GET", "/admin/deleted-data/list", "list"},
		{"POST", "/admin/deleted-data/preview", "list"},
		{"POST", "/admin/deleted-data/restore", "restore"},
		{"POST", "/admin/deleted-data/purge", "purge"},
	} {
		got, found := permissionCodesForRoute(test.method, test.path)
		if !found {
			t.Fatalf("missing permission rule for %s", test.path)
		}
		got = append([]string(nil), got...)
		want := recyclecatalog.DeletedDataPermissionCodes(test.action)
		sort.Strings(got)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s route permissions differ from registered resources", test.path)
		}
	}
}

func TestDeletedDataAuditingCannotBeDisabledByOptionalModules(t *testing.T) {
	if !isOperationLogModuleEnabled(context.Background(), "deleted-data") {
		t.Fatal("permission recovery and permanent deletion must be audited")
	}
}

func TestDeletedDataMutationCommitsBeforeSessionCacheCleanup(t *testing.T) {
	for _, request := range []any{deleteddatav1.RestoreReq{}, deleteddatav1.PurgeReq{}} {
		meta, ok := reflect.TypeOf(request).FieldByName("Meta")
		if !ok || meta.Tag.Get("transaction") != "service" {
			t.Fatalf("%T must own its tenant transaction so session cleanup follows commit", request)
		}
	}
}

// 我的套餐的四个接口各自校验对应权限码：查看、申请续费、取消续费订单。
func TestSubscriptionRoutesRequireTheirPermissionCodes(t *testing.T) {
	cases := []struct {
		method, path string
		want         []string
	}{
		{http.MethodGet, "/api/v1/admin/subscription/overview", []string{"system:subscription:view"}},
		{http.MethodGet, "/api/v1/admin/subscription/order/list", []string{"system:subscription:view"}},
		{http.MethodPost, "/api/v1/admin/subscription/renew", []string{"system:subscription:renew"}},
		{http.MethodPost, "/api/v1/admin/subscription/order/cancel", []string{"system:subscription:cancel"}},
	}
	for _, tc := range cases {
		codes, ok := permissionCodesForRoute(tc.method, tc.path)
		if !ok || !reflect.DeepEqual(codes, tc.want) {
			t.Fatalf("%s %s codes=%v ok=%v, want %v", tc.method, tc.path, codes, ok, tc.want)
		}
		if IsPermissionExemptRoute(tc.method, tc.path) {
			t.Fatalf("%s %s must not skip the permission check", tc.method, tc.path)
		}
	}
}

// 已过期、宽限期的租户只读，但必须能申请续费和取消自己的续费申请，其他写操作仍然拒绝。
func TestReadOnlyTenantsCanStillRequestRenewal(t *testing.T) {
	for _, path := range []string{"/api/v1/admin/subscription/renew", "/api/v1/admin/subscription/order/cancel", "/admin/subscription/renew/"} {
		if !allowedWhileReadOnly(http.MethodPost, path) {
			t.Fatalf("POST %s must be allowed while the tenant is read-only", path)
		}
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/admin/user/create"},
		{http.MethodPost, "/api/v1/admin/platform/commerce/order/create"},
		{http.MethodPut, "/api/v1/admin/subscription/renew"},
	} {
		if allowedWhileReadOnly(route.method, route.path) {
			t.Fatalf("%s %s must stay blocked while the tenant is read-only", route.method, route.path)
		}
	}
}
