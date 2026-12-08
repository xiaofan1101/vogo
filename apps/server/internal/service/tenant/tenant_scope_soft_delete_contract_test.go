package tenant

import (
	"os"
	"strings"
	"testing"
)

func TestTenantScopeLocatorsExcludeSoftDeletedTenants(t *testing.T) {
	source, err := os.ReadFile("../../library/tenancy/tenant_scope.go")
	if err != nil {
		t.Fatalf("read tenant_scope.go: %v", err)
	}
	if count := strings.Count(string(source), "WhereNull(tenantColumns.DeletedAt)"); count < 2 {
		t.Fatalf("single and list tenant scope locators must both exclude soft-deleted tenants; found %d filters", count)
	}
}
