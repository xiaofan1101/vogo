package repocheck

import (
	"sync"
	"testing"

	"vogo/internal/service/agentmanager"
	"vogo/internal/service/jobcenter"
	"vogo/internal/service/monitor"
	"vogo/internal/service/monitor/cron"
	"vogo/internal/service/system/attachment"
	"vogo/internal/service/system/user"
	"vogo/internal/service/tenant"
	"vogo/internal/service/tenant/backup"
)

func TestProcessServicesShareState(t *testing.T) {
	checkInstance(t, cron.Default)
	checkInstance(t, monitor.DefaultTelemetry)
	checkInstance(t, monitor.Default)
	checkInstance(t, backup.Default)
	checkInstance(t, tenant.Default)
	checkInstance(t, attachment.Default)
	checkInstance(t, user.Default)
	checkInstance(t, jobcenter.Default)
	checkInstance(t, agentmanager.Default)
}

func checkInstance[T any](t *testing.T, get func() *T) {
	t.Helper()
	first := get()
	if first == nil {
		t.Fatalf("missing service %T", first)
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if get() != first {
				t.Errorf("different process instances for %T", first)
			}
		})
	}
	wg.Wait()
}
