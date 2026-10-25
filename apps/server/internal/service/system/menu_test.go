package system

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/model"
)

func TestHasPlatformSuperRoleCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(hasPlatformSuperRoleCode("default", []string{"superadmin"}), true)
		t.Assert(hasPlatformSuperRoleCode("default", []string{"admin", "superadmin"}), true)
		t.Assert(hasPlatformSuperRoleCode("tenant_a", []string{"superadmin"}), false)
		t.Assert(hasPlatformSuperRoleCode("default", []string{"admin", "tenant_admin"}), false)
		t.Assert(hasPlatformSuperRoleCode("default", []string{}), false)
	})
}

func TestMenuButtonRequiresPermissionCode(t *testing.T) {
	if err := validateMenuEditInput(&model.MenuEditInput{Type: menuTypeButton, AuthCode: "  "}); err == nil {
		t.Fatal("a permission button without a permission code grants nothing and must be rejected")
	}
	if err := validateMenuEditInput(&model.MenuEditInput{Type: menuTypeButton, AuthCode: "system:user:add"}); err != nil {
		t.Fatalf("button with a permission code must be accepted: %v", err)
	}
	if err := validateMenuEditInput(&model.MenuEditInput{Type: menuTypeMenu}); err != nil {
		t.Fatalf("pages do not need a permission code: %v", err)
	}
}

func TestMenuExternalAddressesAcceptOnlyWebPages(t *testing.T) {
	invalid := []model.MenuEditInput{
		{Type: menuTypeMenu, Link: "javascript:alert(1)"},
		{Type: menuTypeMenu, IframeSrc: "ftp://example.com/report"},
		{Type: menuTypeMenu, Link: "https://example.com", IframeSrc: "https://example.com/embed"},
		{Type: menuTypeButton, AuthCode: "system:user:add", Link: "https://example.com"},
		{Type: menuTypeDirectory, IframeSrc: "https://example.com/embed"},
	}
	for _, input := range invalid {
		if err := validateMenuEditInput(&input); err == nil {
			t.Fatalf("menu address must be rejected: %+v", input)
		}
	}
	for _, input := range []model.MenuEditInput{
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
