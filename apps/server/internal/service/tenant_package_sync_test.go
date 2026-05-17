package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestTenantPackageMenuDelta(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		added, removed := tenantPackageMenuDelta([]int64{1, 2, 3}, []int64{2, 3, 4})
		t.Assert(added, []int64{4})
		t.Assert(removed, []int64{1})

		added, removed = tenantPackageMenuDelta(nil, []int64{1})
		t.Assert(added, []int64{1})
		t.Assert(len(removed), 0)
	})
}

func TestTenantMenuBusinessKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(tenantMenuBusinessKey(tenantMenuSeedRow{AuthCode: "system:user:list"}), "auth:system:user:list")
		t.Assert(tenantMenuBusinessKey(tenantMenuSeedRow{Path: "/system/user"}), "path:/system/user")
		t.Assert(tenantMenuBusinessKey(tenantMenuSeedRow{Name: "System"}), "name:System")
	})
}
