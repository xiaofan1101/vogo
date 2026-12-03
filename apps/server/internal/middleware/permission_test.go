package middleware

import (
	"net/http"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	systemconfig "vogo/internal/service/system/config"
)

func TestPermissionCodesForRoute(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/user/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/delete", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:delete"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/platform/package/status", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"tenant:package:status"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/user/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/unlock", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:unlock"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/lock", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:lock"})

		_, ok = permissionCodesForRoute(http.MethodPost, "/admin/account-lock/unlock", false)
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
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/generated/example/list", false)
	if !ok {
		t.Fatal("generated route permission rule was not registered")
	}
	if len(codes) != 1 || codes[0] != "generated:example:list" {
		t.Fatalf("unexpected permission codes: %#v", codes)
	}
}

func TestPermissionPathsSupportApiV1AdminPrefix(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		codes, ok := permissionCodesForRoute(http.MethodGet, "/api/v1/admin/user/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:list"})

		t.Assert(isPermissionExemptRoute(http.MethodGet, "/api/v1/admin/user/info"), true)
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
			{"/admin/storage-config/edit", "system:storage-config:edit"},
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
			codes, ok := permissionCodesForRoute(http.MethodPost, tc.path, false)
			t.Assert(ok, true)
			t.AssertIN(tc.code, codes)
		}

		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/dict-type/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:dict-type:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/dict-type/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:dict-type:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/attachment/upload", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:upload"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/attachment/references", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/platform/gen/execute", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"dev:gen:execute"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/online/kick", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"monitor:online:kick"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/platform/commerce/payment/channel-list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"tenant:commerce:pay"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/attachment/sign-url", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/member/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/avatar/upload", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:add", "member:tenant-member:edit"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/member/level/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{
			"member:level:list",
			"member:tenant-member:list",
			"member:tenant-member:add",
			"member:tenant-member:edit",
		})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cms/article/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"cms:article:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cms/site", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"cms:site:view"})
		for _, path := range []string{"/admin/cms/site/appearance", "/admin/cms/site/seo", "/admin/cms/site/section"} {
			codes, ok = permissionCodesForRoute(http.MethodPost, path, false)
			t.Assert(ok, true)
			t.Assert(codes, []string{"cms:site:edit"})
		}

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cron/log/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-list"})
		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cron/log/detail", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-list"})
		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/cron/log/retry", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-retry"})
		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/cron/log/clear", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-clear"})

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/cron-log/list", false)
		t.Assert(ok, false)

		// 迁移状态、存储状态已删除，不再有对应路由。
		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/migration/list", false)
		t.Assert(ok, false)
		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/storage", false)
		t.Assert(ok, false)

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/monitor/overview", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"monitor:overview:view"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/balance/adjust", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:balance:adjust"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/export-task/create", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:export:create"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/sms/send", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"sms:send"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/cms/doc/save", true)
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
			{http.MethodPost, "/admin/platform/agent-manager/environments/save", "agent-manager:environment:manage"},
			{http.MethodPost, "/admin/platform/agent-manager/environments/status", "agent-manager:environment:manage"},
			{http.MethodPost, "/admin/platform/agent-manager/environments/delete", "agent-manager:environment:manage"},
		} {
			codes, ok := permissionCodesForRoute(tc.method, tc.path, false)
			t.Assert(ok, true)
			t.AssertIN(tc.code, codes)
		}
	})
}

func TestPermissionExemptRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/user/info"), true)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/menu/all"), true)
		// 字典选项是页面下拉框的公共数据，登录即可读取；字典管理接口仍需权限。
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/dict-data/options"), true)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/dict-data/list"), false)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/auth/codes"), true)
		t.Assert(isPermissionExemptRoute(http.MethodPost, "/admin/auth/logout"), true)
		t.Assert(isPermissionExemptRoute(http.MethodPost, "/admin/auth/unlock"), true)
		t.Assert(isPermissionExemptRoute(http.MethodPost, "/admin/user/change-password"), true)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/user/list"), false)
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
		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/user/mfa/reset", false)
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
			t.Assert(isPermissionExemptRoute(route[0], route[1]), true)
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

// 租户维护时管理员仍要能打开系统参数关掉维护；全局维护只有平台能关，租户只保留页面初始化和退出。
func TestMaintenanceAllowsOnlyWhatEachModeNeeds(t *testing.T) {
	tenantMaintenance := systemconfig.Maintenance{Enabled: true, Message: "租户维护中"}
	globalMaintenance := systemconfig.Maintenance{Enabled: true, Global: true, Message: "平台升级中"}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if !maintenanceAllows(tenantMaintenance, method, "/admin/config/settings") {
			t.Fatalf("%s /admin/config/settings must stay reachable during tenant maintenance", method)
		}
		if maintenanceAllows(globalMaintenance, method, "/admin/config/settings") {
			t.Fatalf("%s /admin/config/settings must be blocked during global maintenance", method)
		}
	}
	for _, state := range []systemconfig.Maintenance{tenantMaintenance, globalMaintenance} {
		if !maintenanceAllows(state, http.MethodGet, "/admin/user/info") || !maintenanceAllows(state, http.MethodPost, "/admin/auth/logout") {
			t.Fatalf("pages must still load and users must still log out during maintenance %+v", state)
		}
		// 必须先改初始密码的管理员不改密就进不了系统参数，也就关不掉租户维护。
		if !maintenanceAllows(state, http.MethodPost, "/admin/user/change-password") {
			t.Fatalf("a forced password change must stay possible during maintenance %+v", state)
		}
		if maintenanceAllows(state, http.MethodPost, "/admin/user/edit") {
			t.Fatalf("ordinary writes must stay blocked during maintenance %+v", state)
		}
	}
	if !maintenanceAllows(systemconfig.Maintenance{}, http.MethodPost, "/admin/user/edit") {
		t.Fatal("requests must pass when there is no maintenance")
	}
}

// 修复前环境和集群的增删改要求“管理配置应用”（config-center:app:manage），而菜单和权限目录把它们写在
// “管理环境集群及命名空间”（config-center:namespace:manage）名下：管理员照着菜单授权会判断错谁能改环境审批策略。
func TestConfigCenterEnvironmentAndClusterRoutesUseTheNamespaceManagePermission(t *testing.T) {
	for _, route := range []string{
		"/admin/config-center/environments/save", "/admin/config-center/environments/delete",
		"/admin/config-center/clusters/save", "/admin/config-center/clusters/delete",
	} {
		codes, ok := permissionCodesForRoute("POST", route, false)
		if !ok || len(codes) != 1 || codes[0] != "config-center:namespace:manage" {
			t.Errorf("%s must require config-center:namespace:manage, got %v", route, codes)
		}
	}
}
