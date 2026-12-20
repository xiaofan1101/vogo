package middleware

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/hack/contract"
	recyclecatalog "vogo/internal/library/recyclecatalog"
)

// 代码生成的模块在回收站目录登记资源后，由生成的控制器把它的 :deleted:list|restore|purge 交给回收站接口：查看、预览认
// :deleted:list，恢复、永久删除各认自己的动作，接口认的权限码仍与回收站目录一致。资源没登记在目录里时启动即失败，
// 回收站接口不能多出服务层不认的权限码。
func TestGeneratedRecycleBinResourceJoinsTheDeletedDataRoutes(t *testing.T) {
	const resource = "demo:generated-item"
	saved := map[string]permissionRule{"GET /admin/reference/options": permissionRules["GET /admin/reference/options"]}
	for key := range deletedDataRouteActions {
		saved[key] = permissionRules[key]
	}
	t.Cleanup(func() {
		delete(recyclecatalog.DeletedDataResources, resource)
		for key, rule := range saved {
			permissionRules[key] = rule
		}
	})

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("a resource missing from the recycle bin catalog was accepted")
			}
		}()
		RegisterDeletedDataResource(resource)
	}()

	recyclecatalog.RegisterGeneratedResource(resource, recyclecatalog.DeletedDataResource{
		Table: "demo_item", Fields: []string{"name"},
		Query:      func(context.Context) *gdb.Model { return nil },
		ClearAudit: func(context.Context) any { return nil },
	})
	RegisterDeletedDataResource(resource)
	if codes, ok := permissionCodesForRoute("GET", "/admin/reference/options", false); !ok || !slices.Contains(codes, resource+":list") {
		t.Fatalf("generated parent list permission missing: %v", codes)
	}
	for _, test := range []struct{ method, path, action string }{
		{http.MethodGet, "/admin/deleted-data/list", "list"},
		{http.MethodPost, "/admin/deleted-data/preview", "list"},
		{http.MethodPost, "/admin/deleted-data/restore", "restore"},
		{http.MethodPost, "/admin/deleted-data/purge", "purge"},
	} {
		got, found := permissionCodesForRoute(test.method, test.path, false)
		if !found || !slices.Contains(got, resource+":deleted:"+test.action) {
			t.Fatalf("%s %s does not accept %s:deleted:%s: %v", test.method, test.path, resource, test.action, got)
		}
		got = append([]string(nil), got...)
		want := recyclecatalog.DeletedDataPermissionCodes(test.action)
		sort.Strings(got)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s route permissions differ from the recycle bin catalog", test.path)
		}
	}
}

// 接口契约按 hack/contract 的同一张表给回收站接口加上生成模块的权限码，两边的接口和动作要一致。
func TestDeletedDataRouteActionsMatchTheAPIContract(t *testing.T) {
	if !reflect.DeepEqual(deletedDataRouteActions, contract.DeletedDataRouteActions) {
		t.Fatalf("middleware %v and contract %v disagree", deletedDataRouteActions, contract.DeletedDataRouteActions)
	}
}

func TestReferenceOptionsPermissionsMatchParentPages(t *testing.T) {
	var want []string
	for key, resource := range recyclecatalog.DeletedDataResources {
		if resource.IsReferenceParent() {
			want = append(want, recyclecatalog.DeletedDataSeedCode(key))
		}
	}
	sort.Strings(want)
	want = slices.Compact(want)
	got, ok := permissionCodesForRoute("GET", "/admin/reference/options", false)
	codes := slices.Clone(got)
	sort.Strings(codes)
	if !ok || !slices.Equal(codes, want) {
		t.Fatalf("reference route codes = %v, want %v", codes, want)
	}
}
