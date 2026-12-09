package monitor

import (
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestMonitorHostSamplesAreGlobalAndCollectedOnce(t *testing.T) {
	source := sourcecheck.Read(t, "monitor_host.go")
	body := sourcecheck.MethodBody(t, source, "CollectHostSamples")
	if strings.Contains(body, "WithTenantContext") {
		t.Fatal("global host sampling must not fan out by tenant; found WithTenantContext")
	}
	if !strings.Contains(body, `Model("public." + dao.MonitorHostSample.Table())`) {
		t.Fatal("host sampler must write the schema-qualified global table")
	}
}
