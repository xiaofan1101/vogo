package monitor

import (
	"os"
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

func TestMonitorHostSamplesAreGlobalAndCollectedOnce(t *testing.T) {
	publicSQL, err := os.ReadFile("../../../manifest/sql/public.sql")
	if err != nil {
		t.Fatal(err)
	}
	sharedSQL, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(publicSQL), "CREATE TABLE public.monitor_host_sample") {
		t.Fatal("host samples must be stored once in public schema")
	}
	if strings.Contains(string(sharedSQL), "CREATE TABLE shared.monitor_host_sample") {
		t.Fatal("host samples must not be duplicated into every tenant schema")
	}

	source := sourcecheck.Read(t, "monitor_host.go")
	body := sourcecheck.MethodBody(t, source, "CollectHostSamples")
	for _, forbidden := range []string{"listTenantScopes", "WithTenantContext", "TenantId:"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("global host sampling must not fan out by tenant; found %s", forbidden)
		}
	}
	if !strings.Contains(body, `Model("public." + dao.MonitorHostSample.Table())`) {
		t.Fatal("host sampler must write the schema-qualified global table")
	}
}
