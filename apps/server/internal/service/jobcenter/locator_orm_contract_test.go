package jobcenter

import (
	"os"
	"strings"
	"testing"
)

func TestIdentityLocatorCRUDUsesGeneratedDAO(t *testing.T) {
	for _, file := range []string{"admin_job.go", "agent.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"public.agent_identity_locator", "public.job_trigger_identity_locator"} {
			if strings.Contains(string(source), table) {
				t.Fatalf("%s must use generated DAO/DO instead of raw %s access", file, table)
			}
		}
	}
}

func TestPublicTenantLookupsUseGeneratedDAO(t *testing.T) {
	for _, file := range []string{"service.go", "maintenance.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(source), "FROM public.tenant") {
			t.Fatalf("%s must use dao.Tenant.Schema(\"public\") for ordinary tenant lookups", file)
		}
	}
}
