package tenant

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/service/system/menuseed"
)

func TestBuildTenantSeedMenuAllowSetIncludesAncestors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rows := []menuseed.TenantMenuSeedRow{
			{Id: 10, Pid: 0},
			{Id: 11, Pid: 10},
			{Id: 12, Pid: 11},
			{Id: 20, Pid: 0},
		}

		allowed := menuseed.BuildTenantSeedMenuAllowSet(rows, []int64{12})

		t.Assert(allowed[10], true)
		t.Assert(allowed[11], true)
		t.Assert(allowed[12], true)
		t.Assert(allowed[20], false)
	})
}

func TestBuildTenantSeedMenuAllowSetEmptyMeansNoMenu(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rows := []menuseed.TenantMenuSeedRow{
			{Id: 10, Pid: 0},
			{Id: 11, Pid: 10},
		}

		allowed := menuseed.BuildTenantSeedMenuAllowSet(rows, nil)

		t.Assert(len(allowed), 0)
	})
}

func TestBuildTenantSeedMenuAllowSetSupportsConfigCenterPackagePermissions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rows := []menuseed.TenantMenuSeedRow{
			{Id: 1300, Pid: 0, Name: "ConfigCenter"},
			{Id: 1301, Pid: 1300, Name: "ConfigCenterConfig"},
			{Id: 13104, Pid: 1301, AuthCode: "config-center:item:edit"},
			{Id: 400, Pid: 0, Name: "Tenant"},
		}

		allowed := menuseed.BuildTenantSeedMenuAllowSet(rows, []int64{13104})

		t.Assert(allowed[1300], true)
		t.Assert(allowed[1301], true)
		t.Assert(allowed[13104], true)
		t.Assert(allowed[400], false)
	})
}

func TestValidateTenantId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(tenantvalidation.ValidateTenantId("tenant_a01"))
		t.AssertNE(tenantvalidation.ValidateTenantId("tenant';drop schema shared;--"), nil)
		t.AssertNE(tenantvalidation.ValidateTenantId("tenant-a"), nil)
		t.AssertNE(tenantvalidation.ValidateTenantId(""), nil)
	})
}
