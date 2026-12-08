package dashboard

import (
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

func TestDashboardAggregatesInShortTenantTransactionBeforeRedis(t *testing.T) {
	source := sourcecheck.Read(t, "dashboard.go")
	body := sourcecheck.MethodBody(t, source, "GetStats")
	transactionIndex := strings.Index(body, "WithTenantContext")
	onlineIndex := strings.Index(body, "OnlineCount")
	if transactionIndex < 0 {
		t.Fatal("Dashboard.GetStats must collect database aggregates in WithTenantContext")
	}
	if onlineIndex < 0 || onlineIndex < transactionIndex {
		t.Fatal("Dashboard.GetStats must query Redis only after the tenant database transaction closes")
	}
	sourcecheck.AssertCallOutsideFunctionLiteral(t, source, "GetStats", "OnlineCount")

	for _, helper := range []string{"getTrendTx", "getRegisterTrendTx"} {
		if !strings.Contains(body, helper) {
			t.Fatalf("Dashboard.GetStats must collect %s inside the tenant transaction", helper)
		}
	}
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
