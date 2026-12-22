package dashboard

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestBuildDashboardOverviewForPlatform(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		overview := buildDashboardOverview("default", 12, 30, 3, 8)

		t.Assert(overview.Scope, "platform")
		t.AssertNE(overview.TenantTotal, nil)
		t.Assert(*overview.TenantTotal, 12)
		t.Assert(overview.UserTotal, 30)
	})
}

func TestBuildDashboardOverviewForTenant(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		overview := buildDashboardOverview("tenant_a", 12, 30, 3, 8)

		t.Assert(overview.Scope, "tenant")
		t.Assert(overview.TenantTotal, nil)
		t.Assert(overview.UserTotal, 30)
	})
}
