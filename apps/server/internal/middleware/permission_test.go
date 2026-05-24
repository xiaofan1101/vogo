package middleware

import (
	"net/http"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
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

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/tenant/package/status", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"tenant:package:status"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/user/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:list"})
	})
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
		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/dict-type/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:dict-type:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/dict-type/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:dict-type:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/attachment/upload", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:upload"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/gen/execute", false)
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

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cms/article/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"cms:article:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/cron-log/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron-log:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/migration/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:migration:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/storage", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:storage:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/strategy/event-queue/retry", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"strategy:log:retry"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/strategy/runtime/stats", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"strategy:log:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/strategy/event-schema/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"strategy:event-schema:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/strategy/event-schema/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"strategy:event-schema:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/strategy/event-schema/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"strategy:event-schema:edit"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/data-integration/source/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"data-integration:source:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/data-integration/source/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"data-integration:source:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/data-integration/source/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"data-integration:source:edit"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/data-integration/clean/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"data-integration:clean:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/data-integration/sink/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"data-integration:sink:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/data-integration/sink/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"data-integration:sink:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/data-integration/sink/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"data-integration:sink:edit"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/data-integration/field-template/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"data-integration:field-template:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/agent/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"agent:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/agent/approve", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"agent:approve"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/agent/dispatch", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"agent:dispatch"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/agent/reject", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"agent:reject"})

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/agent/config", false)
		t.Assert(ok, false)

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/agent/field/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"agent:field:list"})

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/agent/task/list", false)
		t.Assert(ok, false)

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/agent/shard/list", false)
		t.Assert(ok, false)

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/execution/agent/list", false)
		t.Assert(ok, false)

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/data-integration/agent/list", false)
		t.Assert(ok, false)

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/data/source/list", false)
		t.Assert(ok, false)

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/rule/data-source/list", false)
		t.Assert(ok, false)

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/data-integration/output-source/list", false)
		t.Assert(ok, false)

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/rule/list", false)
		t.Assert(ok, false)

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/monitor/overview", false)
		t.Assert(ok, false)
	})
}

func TestPlatformControlPathRequiresDefaultTenant(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isPlatformControlPath("/admin/tenant/list"), true)
		t.Assert(isPlatformControlPath("/admin/tenant/package/list"), true)
		t.Assert(isPlatformControlPath("/admin/gen/list"), true)
		t.Assert(isPlatformControlPath("/admin/user/list"), false)

		t.Assert(canAccessPlatformControlPath("default", "/admin/tenant/list"), true)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/admin/tenant/list"), false)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/admin/gen/list"), false)
	})
}

func TestPermissionExemptRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/user/info"), true)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/menu/all"), true)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/auth/codes"), true)
		t.Assert(isPermissionExemptRoute(http.MethodPost, "/admin/auth/logout"), true)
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
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodPost, "/admin/user/change-password"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/admin/user/list"), false)
	})
}
