package service

import (
	"os"
	"strings"
	"testing"
)

func TestRuntimeConfigurationOwnsShortTenantTransaction(t *testing.T) {
	source, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	body := serviceMethodBody(t, string(source), "runtimeValueForTenant")
	for _, expected := range []string{"Tenant().WithTenantContext", "runtimeValueForTenantTx", "tx gdb.TX"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("runtime configuration must bind RLS reads to a short tenant transaction, missing %s", expected)
		}
	}
	for _, forbidden := range []string{"g.DB()", "buildSystemConfigValueQuery"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("runtime configuration must not query tenant tables outside the explicit transaction: found %s", forbidden)
		}
	}
}
