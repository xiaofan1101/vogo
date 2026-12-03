package menuseed

import "testing"

// 下发菜单时排除平台专属的整棵子树：子菜单即使自身权限码不在平台前缀内，只要上级是平台页面也不下发。
func TestTenantSeedExcludesPlatformSubtrees(t *testing.T) {
	rows := []TenantMenuSeedRow{
		{Id: 400, Path: "/tenant"},
		{Id: 404, Pid: 400, Path: "/tenant/audit"},
		{Id: 4041, Pid: 404, AuthCode: "platform:audit:list"},
		{Id: 4099, Pid: 404, AuthCode: "custom:inside-platform-page"},
		{Id: 100, Path: "/system"},
		{Id: 1001, Pid: 100, AuthCode: "system:user:list"},
	}
	allowed := BuildTenantSeedMenuAllowSet(rows, []int64{4041, 4099, 1001})
	for _, id := range []int64{400, 404, 4041, 4099} {
		if allowed[id] {
			t.Fatalf("platform menu %d must not be seeded into a tenant", id)
		}
	}
	if !allowed[1001] || !allowed[100] {
		t.Fatalf("ordinary menus must still be seeded, got %v", allowed)
	}
}

// 「我的套餐」是租户基础菜单：套餐没有勾选、甚至套餐没有任何菜单时也下发，连同上级目录和下面的按钮。
func TestTenantSeedAlwaysIncludesSubscriptionBaseline(t *testing.T) {
	rows := []TenantMenuSeedRow{
		{Id: 200, Path: "/system"},
		{Id: 216, Pid: 200, Path: "/system/subscription"},
		{Id: 2160, Pid: 216, AuthCode: "system:subscription:view"},
		{Id: 2161, Pid: 216, AuthCode: "system:subscription:renew"},
		{Id: 2162, Pid: 216, AuthCode: "system:subscription:cancel"},
		{Id: 201, Pid: 200, Path: "/system/user"},
	}
	for _, packageMenuIds := range [][]int64{nil, {201}} {
		allowed := BuildTenantSeedMenuAllowSet(rows, packageMenuIds)
		for _, id := range []int64{200, 216, 2160, 2161, 2162} {
			if !allowed[id] {
				t.Fatalf("baseline menu %d must be seeded for package %v, got %v", id, packageMenuIds, allowed)
			}
		}
		if allowed[201] != (len(packageMenuIds) > 0) {
			t.Fatalf("ordinary menu must follow the package, package %v got %v", packageMenuIds, allowed)
		}
	}
}

// 「数据导出」也是租户基础菜单：不管套餐勾选了什么，页面和三个按钮都下发给每个租户。
func TestTenantSeedAlwaysIncludesDataExportBaseline(t *testing.T) {
	rows := []TenantMenuSeedRow{
		{Id: 200, Path: "/system"},
		{Id: 217, Pid: 200, Path: "/system/data-export"},
		{Id: 2170, Pid: 217, AuthCode: "system:data-export:list"},
		{Id: 2171, Pid: 217, AuthCode: "system:data-export:create"},
		{Id: 2172, Pid: 217, AuthCode: "system:data-export:download"},
		{Id: 201, Pid: 200, Path: "/system/user"},
	}
	for _, packageMenuIds := range [][]int64{nil, {201}} {
		allowed := BuildTenantSeedMenuAllowSet(rows, packageMenuIds)
		for _, id := range []int64{200, 217, 2170, 2171, 2172} {
			if !allowed[id] {
				t.Fatalf("baseline menu %d must be seeded for package %v, got %v", id, packageMenuIds, allowed)
			}
		}
	}
}
