package menu

import (
	"slices"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
)

func TestHasPlatformSuperRoleCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(systemaccess.HasPlatformSuperRoleCode("default", []string{"superadmin"}), true)
		t.Assert(systemaccess.HasPlatformSuperRoleCode("default", []string{"admin", "superadmin"}), true)
		t.Assert(systemaccess.HasPlatformSuperRoleCode("tenant_a", []string{"superadmin"}), false)
		t.Assert(systemaccess.HasPlatformSuperRoleCode("default", []string{"admin", "tenant_admin"}), false)
		t.Assert(systemaccess.HasPlatformSuperRoleCode("default", []string{}), false)
	})
}

func TestMenuButtonRequiresPermissionCode(t *testing.T) {
	if err := validateMenuEditInput(&model.MenuCreateInput{Type: systemaccess.MenuTypeButton, AuthCode: "  "}); err == nil {
		t.Fatal("a permission button without a permission code grants nothing and must be rejected")
	}
	if err := validateMenuEditInput(&model.MenuCreateInput{Type: systemaccess.MenuTypeButton, AuthCode: "system:user:add"}); err != nil {
		t.Fatalf("button with a permission code must be accepted: %v", err)
	}
	if err := validateMenuEditInput(&model.MenuCreateInput{Type: menuTypeMenu}); err != nil {
		t.Fatalf("pages do not need a permission code: %v", err)
	}
}

func TestMenuExternalAddressesAcceptOnlyWebPages(t *testing.T) {
	invalid := []model.MenuCreateInput{
		{Type: menuTypeMenu, Link: "javascript:alert(1)"},
		{Type: menuTypeMenu, IframeSrc: "ftp://example.com/report"},
		{Type: menuTypeMenu, Link: "https://example.com", IframeSrc: "https://example.com/embed"},
		{Type: systemaccess.MenuTypeButton, AuthCode: "system:user:add", Link: "https://example.com"},
		{Type: MenuTypeDirectory, IframeSrc: "https://example.com/embed"},
	}
	for _, input := range invalid {
		if err := validateMenuEditInput(&input); err == nil {
			t.Fatalf("menu address must be rejected: %+v", input)
		}
	}
	for _, input := range []model.MenuCreateInput{
		{Type: menuTypeMenu, Link: "https://example.com/docs"},
		{Type: menuTypeMenu, IframeSrc: "http://grafana.internal/d/1"},
	} {
		if err := validateMenuEditInput(&input); err != nil {
			t.Fatalf("web address must be accepted: %+v, %v", input, err)
		}
	}
}

func TestFrontendMenuCarriesPageCacheAndExternalAddresses(t *testing.T) {
	tree := buildFrontendMenuTree([]menuRow{
		{Id: 1, Name: "Docs", Path: "/docs", Type: menuTypeMenu, Link: "https://example.com/docs"},
		{Id: 2, Name: "Grafana", Path: "/grafana", Type: menuTypeMenu, IframeSrc: "https://grafana.example.com"},
		{Id: 3, Name: "Users", Path: "/system/user", Component: "/system/user/index", Type: menuTypeMenu, KeepAlive: true},
	})
	if tree[0].Meta.Link != "https://example.com/docs" || tree[0].Component != "IFrameView" {
		t.Fatalf("external link must open through the iframe view route: %+v", tree[0])
	}
	if tree[1].Meta.IframeSrc != "https://grafana.example.com" || tree[1].Component != "IFrameView" {
		t.Fatalf("embedded page must render in the iframe view: %+v", tree[1])
	}
	if !tree[2].Meta.KeepAlive || tree[2].Component != "/system/user/index" {
		t.Fatalf("page cache flag must reach the router: %+v", tree[2])
	}
}

// 生产模式不下发开发工具菜单：代码生成接口在生产模式一律拒绝，留着菜单只会让人点进去报错。
func TestDevToolMenusAreHiddenInProductionMode(t *testing.T) {
	rows := []menuRow{
		{Id: 500, Path: "/dev"},
		{Id: 501, Pid: 500, Path: "/dev/gen"},
		{Id: 502, Pid: 500, Path: "/dev/gen/config/:id"},
		{Id: 600, Path: "/devices"},
		{Id: 700, Path: "/system"},
	}
	ids := func(rows []menuRow) []int64 {
		result := make([]int64, 0, len(rows))
		for _, row := range rows {
			result = append(result, row.Id)
		}
		return result
	}
	if got := ids(menusVisibleInMode(rows, "product")); !slices.Equal(got, []int64{600, 700}) {
		t.Fatalf("product mode must hide dev tool menus, got %v", got)
	}
	if got := ids(menusVisibleInMode(rows, "develop")); !slices.Equal(got, []int64{500, 501, 502, 600, 700}) {
		t.Fatalf("develop mode must keep every menu, got %v", got)
	}
}
