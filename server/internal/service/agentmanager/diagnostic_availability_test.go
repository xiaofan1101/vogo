package agentmanager

import (
	"slices"
	"testing"

	agentmodel "vogo/internal/model/agentmanager"
)

func TestDiagnosticAvailabilityRequiresExplicitUnavailableMetrics(t *testing.T) {
	memory := int64(0)
	report := agentmodel.DiagnosticReport{
		MemoryBytes:        &memory,
		UnavailableMetrics: []string{"cpuPercent", "diskFreeBytes", "hostCpuPercent", "hostDisks", "hostMemory", "openFds", "websocketRttMs"},
		HandlerMetrics:     map[string]any{"python": map[string]any{"running": 0}},
	}
	metrics, err := diagnosticMetricsForStorage(report)
	if err != nil {
		t.Fatal(err)
	}
	unavailable := diagnosticUnavailableMetrics(metrics)
	if !slices.Equal(unavailable, []string{"cpuPercent", "diskFreeBytes", "hostCpuPercent", "hostDisks", "hostMemory", "openFds", "websocketRttMs"}) {
		t.Fatalf("unavailable metric metadata was not preserved: %#v", metrics)
	}
	if _, leaked := metrics[diagnosticUnavailableMetricsKey]; leaked {
		t.Fatal("reserved availability metadata must not leak through handlerMetrics")
	}

	invalid := report
	invalid.UnavailableMetrics = nil
	if _, err = diagnosticMetricsForStorage(invalid); err == nil {
		t.Fatal("a missing optional sample was accepted without unavailableMetrics")
	}
	cpu := 0.0
	invalid = report
	invalid.CpuPercent = &cpu
	if _, err = diagnosticMetricsForStorage(invalid); err == nil {
		t.Fatal("a sampled metric was also marked unavailable")
	}
}
