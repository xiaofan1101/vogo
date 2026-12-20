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
	modules, err := readGeneratedModules(controllerDir)
	if err != nil {
		t.Fatal(err)
	}
	bindings, err := generatedRouteBindings(modules, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 2 || bindings[0] != (routeBinding{Prefix: "/api/v1/admin/demo/order_item", Controller: "generatedOrderItem", Method: "List"}) ||
		bindings[1].Method != "Edit" {
		t.Fatalf("bindings = %#v", bindings)
	}
	permissionFile := filepath.Join(t.TempDir(), "permission.go")
	if err := os.WriteFile(permissionFile, []byte(testPermissionRules), 0o600); err != nil {
		t.Fatal(err)
	}
	permissions, err := permissionRules(permissionFile, modules)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"GET /admin/demo/order_item/list":  "demo:order-item:list",
		"POST /admin/demo/order_item/edit": "create=demo:order-item:add; update=demo:order-item:edit",
		"GET /admin/reference/options":     "system:post:list,demo:order-item:list",
		"GET /admin/deleted-data/list":     "system:post:deleted:list,demo:order-item:deleted:list",
		"POST /admin/deleted-data/preview": "system:post:deleted:list,demo:order-item:deleted:list",
		"POST /admin/deleted-data/restore": "system:post:deleted:restore,demo:order-item:deleted:restore",
		"POST /admin/deleted-data/purge":   "system:post:deleted:purge,demo:order-item:deleted:purge",
		"GET /admin/post/list":             "system:post:list",
	} {
		if permissions[key] != want {
			t.Errorf("%s = %q, want %q", key, permissions[key], want)
		}
	}

	// 有生成的控制器、路由却没有挂载生成模块的地方时，这些接口实际不可用，生成契约时直接报错。
	if _, err := generatedRouteBindings(modules, ""); err == nil || !strings.Contains(err.Error(), "GeneratedRoutes") {
		t.Fatalf("expected an error about the missing mount point, got %v", err)
	}
}

// testPermissionRules 是 permission.go 规则表的写法：一行一条规则。
const testPermissionRules = `package middleware

var permissionRules = map[string]permissionRule{
	"GET /admin/post/list": {codes: []string{"system:post:list"}},
	"GET /admin/reference/options": {codes: []string{"system:post:list"}},
    "GET /admin/deleted-data/list": {codes: []string{"system:post:deleted:list"}},
	"POST /admin/deleted-data/preview": {codes: []string{"system:post:deleted:list"}},
	"POST /admin/deleted-data/restore": {codes: []string{"system:post:deleted:restore"}},
	"POST /admin/deleted-data/purge": {codes: []string{"system:post:deleted:purge"}},
}
`

// 切片字段的校验标签按 GoFrame 的写法读：foreach 只让紧跟的下一条规则逐个校验元素。max-length:100|foreach|length:0,32
// 写成最多 100 条、每条最多 32 个字符，不能把元素的长度当成条数。
func TestForeachRulesDescribeSliceItems(t *testing.T) {
	schema := map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}}
	applyFieldTags(schema, `v:"required|max-length:100|foreach|length:0,32#a|b||c"`)
	items := schema["items"].(map[string]interface{})
	if schema["maxItems"] != int64(100) || schema["minItems"] != nil || items["maxLength"] != int64(32) || items["minLength"] != int64(0) {
		t.Fatalf("schema = %#v, items = %#v", schema, items)
	}
	// foreach 只管下一条：之后的规则又回到整个字段。
	schema = map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}}
	applyFieldTags(schema, `v:"foreach|bail|max-length:64|max-length:20"`)
	items = schema["items"].(map[string]interface{})
	if schema["maxItems"] != int64(20) || items["maxLength"] != int64(64) {
		t.Fatalf("schema = %#v, items = %#v", schema, items)
	}
	// 元素是结构体（$ref）时不改引用的组件。
	ref := map[string]interface{}{"$ref": "#/components/schemas/Item"}
	schema = map[string]interface{}{"type": "array", "items": ref}
	applyFieldTags(schema, `v:"max-length:10|foreach|max-length:5"`)
	if len(ref) != 1 || schema["maxItems"] != int64(10) {
		t.Fatalf("schema = %#v, ref = %#v", schema, ref)
	}
}
