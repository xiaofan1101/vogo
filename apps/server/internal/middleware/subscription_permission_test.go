package middleware

import (
	"net/http"
	"reflect"
	"testing"
)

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
		codes, ok := permissionCodesForRoute(tc.method, tc.path, false)
		if !ok || !reflect.DeepEqual(codes, tc.want) {
			t.Fatalf("%s %s codes=%v ok=%v, want %v", tc.method, tc.path, codes, ok, tc.want)
		}
		if isPermissionExemptRoute(tc.method, tc.path) {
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
		{http.MethodPost, "/api/v1/admin/user/edit"},
		{http.MethodPost, "/api/v1/admin/platform/commerce/order/create"},
		{http.MethodPut, "/api/v1/admin/subscription/renew"},
	} {
		if allowedWhileReadOnly(route.method, route.path) {
			t.Fatalf("%s %s must stay blocked while the tenant is read-only", route.method, route.path)
		}
	}
}
