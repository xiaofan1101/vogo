package middleware

import (
	"slices"
	"testing"
)

// 编辑租户的表单先读租户详情，回填列表里没有的联系邮箱、宽限天数和备注，读不到就不允许保存：只授了编辑权限的角色
// 也要能读详情，否则打开编辑就保存不了。只授了查看详情的照旧能读。
func TestTenantEditPermissionCanReadTheDetailTheEditFormNeeds(t *testing.T) {
	codes, ok := permissionCodesForRoute("GET", "/admin/platform/tenant/detail")
	if !ok || !slices.Contains(codes, "tenant:edit") || !slices.Contains(codes, "tenant:detail") {
		t.Fatalf("tenant detail codes = %v, want either tenant:detail or tenant:edit to grant it", codes)
	}
}
