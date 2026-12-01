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
