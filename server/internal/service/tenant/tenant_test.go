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

// 套餐只勾选了按钮权限时，按钮所在的页面和一级菜单也要放进租户菜单，否则按钮挂不上去；没勾选的菜单不放。
func TestBuildTenantSeedMenuAllowSetAddsAncestorsOfGrantedButtons(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rows := []menuseed.TenantMenuSeedRow{
			{Id: 1400, Pid: 0, Name: "JobCenter"},
			{Id: 1402, Pid: 1400, Name: "JobCenterJobs"},
			{Id: 14020, Pid: 1402, AuthCode: "job-center:job:list"},
			{Id: 400, Pid: 0, Name: "Tenant"},
		}

		allowed := menuseed.BuildTenantSeedMenuAllowSet(rows, []int64{14020})

		t.Assert(allowed[1400], true)
		t.Assert(allowed[1402], true)
		t.Assert(allowed[14020], true)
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
