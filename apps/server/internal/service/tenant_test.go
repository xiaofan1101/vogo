package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestBuildTenantSeedMenuAllowSetIncludesAncestors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rows := []tenantMenuSeedRow{
			{Id: 10, Pid: 0},
			{Id: 11, Pid: 10},
			{Id: 12, Pid: 11},
			{Id: 20, Pid: 0},
		}

		allowed := buildTenantSeedMenuAllowSet(rows, []int64{12})

		t.Assert(allowed[10], true)
		t.Assert(allowed[11], true)
		t.Assert(allowed[12], true)
		t.Assert(allowed[20], false)
	})
}

func TestBuildTenantSeedMenuAllowSetEmptyMeansNoMenu(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rows := []tenantMenuSeedRow{
			{Id: 10, Pid: 0},
			{Id: 11, Pid: 10},
		}

		allowed := buildTenantSeedMenuAllowSet(rows, nil)

		t.Assert(len(allowed), 0)
	})
}

func TestValidateTenantId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateTenantId("tenant_a01"))
		t.AssertNE(validateTenantId("tenant';drop schema shared;--"), nil)
		t.AssertNE(validateTenantId("tenant-a"), nil)
		t.AssertNE(validateTenantId(""), nil)
	})
}

func TestEffectiveQuotaLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(effectiveQuotaLimit(10, nil), int64(10))

		override := int64(3)
		t.Assert(effectiveQuotaLimit(10, &override), int64(3))

		unlimited := int64(0)
		t.Assert(effectiveQuotaLimit(10, &unlimited), int64(0))
	})
}

func TestQuotaExceeded(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(quotaExceeded(0, 100, 1), false)
		t.Assert(quotaExceeded(10, 9, 1), false)
		t.Assert(quotaExceeded(10, 10, 1), true)
		t.Assert(quotaExceeded(10, 9, 2), true)
	})
}
