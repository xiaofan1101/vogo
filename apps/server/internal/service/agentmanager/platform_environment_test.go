package agentmanager

import "testing"

func TestResolvePlatformRuntimeTenantRejectsTenantSpoofing(t *testing.T) {
	target, err := resolvePlatformRuntimeTenant("default", "tenant-a")
	if err != nil || target != "tenant-a" {
		t.Fatalf("platform tenant should resolve explicit target, target=%q err=%v", target, err)
	}

	if _, err = resolvePlatformRuntimeTenant("tenant-a", "tenant-b"); err == nil {
		t.Fatal("ordinary tenant must not resolve another tenant")
	}
	if _, err = resolvePlatformRuntimeTenant("default", ""); err == nil {
		t.Fatal("platform target tenant must be explicit")
	}
}
