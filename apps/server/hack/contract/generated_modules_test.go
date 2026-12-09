package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testGeneratedController = `// vogo:generated

package admin

func init() {
	RegisterGeneratedRoute("/demo/order_item",
		generatedOrderItem.List,
		generatedOrderItem.Edit,
	)
	middleware.RegisterPermissionRule("GET", "/admin/demo/order_item/list", []string{"demo:order-item:list"}, "", "")
	middleware.RegisterPermissionRule("POST", "/admin/demo/order_item/edit", nil, "demo:order-item:add", "demo:order-item:edit")
	middleware.RegisterDeletedDataResource("demo:order-item")
}
`

// 生成的模块挂在路由源码遍历 admin.GeneratedRoutes() 的分组下：接口契约按生成的控制器读出每个处理方法的完整前缀和权限，
// 与手写模块的 group.Bind、permission.go 一样进接口文档和字段权限目录。
func TestGeneratedModulesMountUnderTheGeneratedRoutesGroup(t *testing.T) {
	routerDir := writeRouterFiles(t, map[string]string{
		"routes.go": testRoutesEntry,
		"admin/admin.go": `package admin

func Bind(group *ghttp.RouterGroup) {
	group.Group("/admin", func(group *ghttp.RouterGroup) {
		group.Group("/", func(group *ghttp.RouterGroup) {
			for _, route := range admin.GeneratedRoutes() {
				route := route
				group.Group(route.Prefix, func(group *ghttp.RouterGroup) {
					for _, handler := range route.Handlers {
						group.Bind(handler)
					}
				})
			}
		})
	})
}
`,
	})
	_, prefix, err := scanRouteSource(routerDir)
	if err != nil || prefix != "/api/v1/admin" {
		t.Fatalf("generated route prefix = %q, %v", prefix, err)
	}
	controllerDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(controllerDir, "generated_demo_order_item.go"), []byte(testGeneratedController), 0o600); err != nil {
		t.Fatal(err)
	}
	bindings, permissions, err := parseGeneratedModules(controllerDir, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 2 || bindings[0] != (routeBinding{Prefix: "/api/v1/admin/demo/order_item", Controller: "generatedOrderItem", Method: "List"}) ||
		bindings[1].Method != "Edit" {
		t.Fatalf("bindings = %#v", bindings)
	}
	if permissions["GET /admin/demo/order_item/list"] != "demo:order-item:list" ||
		permissions["POST /admin/demo/order_item/edit"] != "create=demo:order-item:add; update=demo:order-item:edit" {
		t.Fatalf("permissions = %#v", permissions)
	}

	// 有生成的控制器、路由却没有挂载生成模块的地方时，这些接口实际不可用，生成契约时直接报错。
	if _, _, err := parseGeneratedModules(controllerDir, ""); err == nil || !strings.Contains(err.Error(), "GeneratedRoutes") {
		t.Fatalf("expected an error about the missing mount point, got %v", err)
	}
}
