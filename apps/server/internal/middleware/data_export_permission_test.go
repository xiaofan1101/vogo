package middleware

import (
	"net/http"
	"reflect"
	"testing"
)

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
		codes, ok := permissionCodesForRoute(tc.method, tc.path, false)
		if !ok || !reflect.DeepEqual(codes, tc.want) {
			t.Fatalf("%s %s codes=%v ok=%v, want %v", tc.method, tc.path, codes, ok, tc.want)
		}
		if isPermissionExemptRoute(tc.method, tc.path) {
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
