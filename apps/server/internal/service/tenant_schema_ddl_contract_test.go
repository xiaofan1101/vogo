package service

import (
	"os"
	"strings"
	"testing"
)

func TestIsolatedTenantProvisioningKeepsDDLInTheTenantTransaction(t *testing.T) {
	tenantSource := readTenantDDLContractSource(t, "tenant.go")
	backupSource := readTenantDDLContractSource(t, "tenant_backup.go")

	for fileName, source := range map[string]string{
		"tenant.go":        tenantSource,
		"tenant_backup.go": backupSource,
	} {
		if !strings.Contains(source, "g.DB().Transaction(ctx") ||
			!strings.Contains(source, "initIsolatedSchemaTx(ctx, tx, schemaName)") {
			t.Fatalf("%s must provision the isolated schema through the same tenant transaction", fileName)
		}
		if strings.Contains(source, `g.DB("ddl")`) {
			t.Fatalf("%s must not split isolated tenant metadata and schema provisioning across database connections", fileName)
		}
	}

	if !strings.Contains(tenantSource, `tx.ExecContext(ctx, "SELECT public.vogo_provision_tenant_schema($1)", schemaName)`) {
		t.Fatal("isolated tenant provisioning must invoke the hardened SECURITY DEFINER function through the existing transaction")
	}
	if strings.Contains(tenantSource, "CREATE SCHEMA IF NOT EXISTS") ||
		strings.Contains(tenantSource, "CREATE TABLE IF NOT EXISTS") {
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
