package dashboard

import (
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestDashboardAggregatesInShortTenantTransactionBeforeRedis(t *testing.T) {
	source := sourcecheck.Read(t, "dashboard.go")
	sourcecheck.AssertCallOutsideFunctionLiteral(t, source, "GetStats", "OnlineCount")

	transactionBoundModels := strings.Count(source, ".TX(tx)") + strings.Count(source, "pgmodel.PublicTX(ctx, tx")
	if transactionBoundModels < 5 {
		t.Fatal("every Dashboard DAO aggregate must bind the explicit tenant transaction")
	}
}

func TestDashboardAggregatesHaveExplicitTenantPredicates(t *testing.T) {
	source := sourcecheck.Read(t, "dashboard.go")
	if strings.Count(source, "Where(do.AdminUser{TenantId: tenantId})") < 2 {
		t.Fatal("Dashboard user count and registration trend must both filter tenant_id explicitly")
	}
	if strings.Count(source, "Where(do.SysLoginLog{TenantId: tenantId})") < 2 {
		t.Fatal("Dashboard login count and activity trend must both filter tenant_id explicitly")
	}
}
