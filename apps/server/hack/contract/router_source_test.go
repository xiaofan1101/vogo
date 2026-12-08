package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRouterFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const testRoutesEntry = `package router

func Bind(s *ghttp.Server) {
	s.Group("/api/v1", func(group *ghttp.RouterGroup) {
		admin.Bind(group)
	})
}
`

// 路由函数在调用处原地展开（包括子包里的 pkg.Xxx(group)），嵌套调用的绑定拿到外层分组的完整前缀。
func TestRouteBindingsFollowRouteFunctionCalls(t *testing.T) {
	dir := writeRouterFiles(t, map[string]string{
		"routes.go": testRoutesEntry,
		"admin/admin.go": `package admin

func Bind(group *ghttp.RouterGroup) {
	group.Group("/admin", func(group *ghttp.RouterGroup) {
		userRoutes(group)
	})
}
`,
		"admin/user.go": `package admin

func userRoutes(group *ghttp.RouterGroup) {
	group.Group("/user", func(group *ghttp.RouterGroup) {
		group.Bind(system.User.List)
	})
}
`,
	})
	bindings, err := parseRouteBindings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 1 || bindings[0].Prefix != "/api/v1/admin/user" || bindings[0].Controller != "User" || bindings[0].Method != "List" {
		t.Fatalf("bindings = %#v", bindings)
	}
}

// 定义了却没从 routes.go 调到的路由函数，说明有一组接口没挂上，生成契约时直接报错。
func TestRouteFunctionsThatAreNeverCalledAreRejected(t *testing.T) {
	dir := writeRouterFiles(t, map[string]string{
		"routes.go": testRoutesEntry,
		"admin/admin.go": `package admin

func Bind(group *ghttp.RouterGroup) {
}

func orphanRoutes(group *ghttp.RouterGroup) {
	group.Bind(system.User.List)
}
`,
	})
	_, err := parseRouteBindings(dir)
	if err == nil || !strings.Contains(err.Error(), "admin.orphanRoutes") {
		t.Fatalf("expected an error naming admin.orphanRoutes, got %v", err)
	}
}
