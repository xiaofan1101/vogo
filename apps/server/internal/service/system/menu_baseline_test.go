package system

import (
	"testing"

	"vogo/internal/consts"
)

// 「我的套餐」只给普通租户：平台租户（包括超级管理员看全部菜单时）不显示它，普通租户照常显示。
func TestSubscriptionMenuIsHiddenForThePlatformTenant(t *testing.T) {
	rows := []menuRow{
		{Id: 200, Path: "/system"},
		{Id: 216, Pid: 200, Path: "/system/subscription"},
		{Id: 201, Pid: 200, Path: "/system/user"},
	}
	platform := menusVisibleForTenant(rows, consts.DefaultTenantId)
	if len(platform) != 2 || platform[0].Id != 200 || platform[1].Id != 201 {
		t.Fatalf("the platform tenant must not see My Subscription, got %+v", platform)
	}
	if tenant := menusVisibleForTenant(rows, "tenant_a"); len(tenant) != 3 {
		t.Fatalf("an ordinary tenant must keep My Subscription, got %+v", tenant)
	}
}
