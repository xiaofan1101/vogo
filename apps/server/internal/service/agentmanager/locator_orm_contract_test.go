package agentmanager

import (
	"os"
	"strings"
	"testing"
)

func TestAgentIdentityLocatorCRUDUsesGeneratedDAO(t *testing.T) {
	for _, file := range []string{"admin_node.go", "enrollment.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(source), "public.agent_identity_locator") {
			t.Fatalf("%s must use dao.AgentIdentityLocator + do instead of raw locator SQL", file)
		}
	}
}

func TestPublicTenantLookupsUseGeneratedDAO(t *testing.T) {
	for _, file := range []string{"admin_helpers.go", "enrollment.go", "maintenance.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(source), "FROM public.tenant") {
			t.Fatalf("%s must use dao.Tenant.Schema(\"public\") for ordinary tenant lookups", file)
		}
	}
}
