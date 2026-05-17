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

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/user/list", false)
		t.Assert(ok, false)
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
