package tenant

import (
	"os"
	"strings"
	"testing"
)

func TestIsolatedTenantProvisioningKeepsDDLInTheTenantTransaction(t *testing.T) {
	tenantSource := readTenantDDLContractSource(t, "tenant.go")
	backupSource := readTenantDDLContractSource(t, "backup/tenant_backup.go")

	for fileName, source := range map[string]string{
		"tenant.go":               tenantSource,
		"backup/tenant_backup.go": backupSource,
	} {
		if !strings.Contains(source, "g.DB().Transaction(ctx") ||
			!strings.Contains(source, "InitIsolatedSchemaTx(ctx, tx, schemaName)") {
			t.Fatalf("%s must provision the isolated schema through the same tenant transaction", fileName)
		}
		if strings.Contains(source, `g.DB("ddl")`) {
			t.Fatalf("%s must not split isolated tenant metadata and schema provisioning across database connections", fileName)
		}
	}

	provisionSource := readTenantDDLContractSource(t, "../../tenancy/provision.go")
	if !strings.Contains(provisionSource, `tx.ExecContext(ctx, "SELECT public.vogo_provision_tenant_schema($1)", schemaName)`) {
		t.Fatal("isolated tenant provisioning must invoke the hardened SECURITY DEFINER function through the existing transaction")
	}
	if strings.Contains(provisionSource, "CREATE SCHEMA IF NOT EXISTS") ||
		strings.Contains(provisionSource, "CREATE TABLE IF NOT EXISTS") {
		t.Fatal("the runtime app role must not execute tenant schema DDL directly")
	}
}

func readTenantDDLContractSource(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
