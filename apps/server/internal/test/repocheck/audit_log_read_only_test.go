package repocheck

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

// 操作日志、后台登录日志和会员登录日志谁都删不掉：这几类日志的接口只能是查看，不能有删除、清空等修改接口。
// 接口清单取自 Server 实际注册的路由（router/admin-openapi.json，由 TestGeneratedFilesAreCurrent 保证是最新的）。
func TestAuditLogRoutesAreReadOnly(t *testing.T) {
	raw, err := os.ReadFile("../../router/admin-openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err = json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	methods := []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodTrace}
	found := 0
	for path, operations := range spec.Paths {
		if !strings.Contains(path, "/oper-log/") && !strings.Contains(path, "/login-log/") {
			continue
		}
		found++
		for _, method := range methods {
			if _, ok := operations[strings.ToLower(method)]; ok && method != http.MethodGet {
				t.Errorf("audit logs must be read-only, but %s %s is registered", method, path)
			}
		}
	}
	if found == 0 {
		t.Fatal("no audit log routes found in the generated OpenAPI; the path patterns are out of date")
	}
}
