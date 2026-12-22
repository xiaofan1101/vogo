package middleware

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 维护期间放行的写接口和按写对待的 GET 都要是真实登记的路由：写错路径时放行的接口会被拒，按写对待的 GET 会照常执行。
func TestRestoreRouteExceptionsAreRegisteredRoutes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "router", "admin-openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	registered := map[string]bool{}
	for path, operations := range document.Paths {
		for method := range operations {
			registered[strings.ToUpper(method)+" "+path] = true
		}
	}
	for _, routes := range []map[string]string{restoreAllowedWrites, restoreWriteGETRoutes} {
		for key := range routes {
			if !registered[key] {
				t.Errorf("%s is not a registered route", key)
			}
		}
	}
	for key := range restoreWriteGETRoutes {
		if !strings.HasPrefix(key, "GET ") {
			t.Errorf("%s is listed as a writing GET but is not a GET", key)
		}
	}
}

// 写请求按方法判断：GET、HEAD 是读（列出的会写数据的 GET 除外），其余都是写（列出的登录、退出等除外）。
func TestRestoreWriteRouteClassifiesByMethod(t *testing.T) {
	for _, tc := range []struct {
		method, route string
		write         bool
	}{
		{"GET", "/api/v1/admin/user/list", false},
		{"HEAD", "/api/v1/admin/user/list", false},
		{"GET", "/api/v1/admin/attachment/chunk/progress", true},
		{"POST", "/api/v1/admin/user/update", true},
		{"PUT", "/api/v1/admin/user/update", true},
		{"DELETE", "/api/v1/admin/user/delete", true},
		{"OPTIONS", "/api/v1/admin/user/update", true},
		{"POST", "/api/v1/admin/auth/unlock", false},
		{"POST", "/api/v1/member/login", false},
		{"POST", "/api/v1/member/register", true},
		{"POST", "/api/v1/member/oauth/register/confirm", true},
		{"POST", "/api/v1/job/trigger", true},
	} {
		if got := restoreWriteRoute(tc.method, tc.route); got != tc.write {
			t.Errorf("restoreWriteRoute(%s %s) = %v, want %v", tc.method, tc.route, got, tc.write)
		}
	}
}
