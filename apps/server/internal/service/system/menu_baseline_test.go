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

// 「数据导出」和「我的套餐」一样是租户基础菜单：平台租户不显示页面和按钮，普通租户照常显示。
func TestDataExportMenuIsHiddenForThePlatformTenant(t *testing.T) {
	rows := []menuRow{
		{Id: 200, Path: "/system"},
		{Id: 217, Pid: 200, Path: "/system/data-export"},
		{Id: 2170, Pid: 217, AuthCode: "system:data-export:list"},
		{Id: 2171, Pid: 217, AuthCode: "system:data-export:create"},
		{Id: 2172, Pid: 217, AuthCode: "system:data-export:download"},
		{Id: 201, Pid: 200, Path: "/system/user"},
	}
	platform := menusVisibleForTenant(rows, consts.DefaultTenantId)
	if len(platform) != 2 || platform[0].Id != 200 || platform[1].Id != 201 {
		t.Fatalf("the platform tenant must not see Data Export, got %+v", platform)
	}
	if tenant := menusVisibleForTenant(rows, "tenant_a"); len(tenant) != len(rows) {
		t.Fatalf("an ordinary tenant must keep Data Export, got %+v", tenant)
	}
}
