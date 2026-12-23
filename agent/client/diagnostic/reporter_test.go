package diagnostic

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"vogo-agent-client/logging"
	"vogo-agent-client/protocol"
)

type fakeAPI struct {
	stats   protocol.TransportStats
	reports []protocol.DiagnosticReport
}

func (f *fakeAPI) ReportDiagnostic(_ context.Context, report protocol.DiagnosticReport) error {
	f.reports = append(f.reports, report)
	return nil
}

func (f *fakeAPI) TransportStats() protocol.TransportStats { return f.stats }

func unchanged(report protocol.DiagnosticReport) (protocol.DiagnosticReport, error) {
	return report, nil
}

func TestSendReportsProcessTransportAndAgentFigures(t *testing.T) {
	rtt := int64(17)
	api := &fakeAPI{stats: protocol.TransportStats{ReconnectCount: 3, WebsocketRTTMs: &rtt, QueueDepth: 4}}
	reporter := NewReporter(api, t.TempDir(), func(report protocol.DiagnosticReport) (protocol.DiagnosticReport, error) {
		report.RunningTasks = 2
		report.QueueDepth++
		return report, nil
	}, logging.Default())

	if err := reporter.Send(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(api.reports) != 1 {
		t.Fatalf("reports sent=%d want=1", len(api.reports))
	}
	report := api.reports[0]
	if report.CollectedAt == "" || report.Goroutines <= 0 || report.HeapBytes <= 0 || report.DiskFreeBytes == nil {
		t.Fatalf("process figures are incomplete: %#v", report)
	}
	if report.ReconnectCount != 3 || report.WebsocketRttMs == nil || *report.WebsocketRttMs != 17 {
		t.Fatalf("transport figures are missing: %#v", report)
	}
	if report.RunningTasks != 2 || report.QueueDepth != 5 {
		t.Fatalf("the Agent's own figures are missing: running=%d queue=%d", report.RunningTasks, report.QueueDepth)
	}
	if slices.Contains(report.UnavailableMetrics, "websocketRttMs") {
		t.Fatalf("a sampled metric was listed as unavailable: %v", report.UnavailableMetrics)
	}
}

func TestCollectReportsTheHostBesideTheProcess(t *testing.T) {
	reporter := NewReporter(&fakeAPI{}, t.TempDir(), unchanged, logging.Default())

	report, err := reporter.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if report.HostCpuPercent == nil || *report.HostCpuPercent < 0 || *report.HostCpuPercent > 100 {
		t.Fatalf("host CPU = %v", report.HostCpuPercent)
	}
	if report.HostMemoryTotal == nil || report.HostMemoryUsed == nil || *report.HostMemoryTotal <= 0 || *report.HostMemoryUsed > *report.HostMemoryTotal {
		t.Fatalf("host memory = %v / %v", report.HostMemoryUsed, report.HostMemoryTotal)
	}
	if len(report.HostDisks) == 0 {
		t.Fatal("the partition holding the data directory is missing")
	}
	for _, name := range []string{"hostCpuPercent", "hostMemory", "hostDisks"} {
		if slices.Contains(report.UnavailableMetrics, name) {
			t.Fatalf("a sampled metric was listed as unavailable: %v", report.UnavailableMetrics)
		}
	}
}

func TestCollectNamesUnsampledMetricsInsteadOfReportingZero(t *testing.T) {
	reporter := NewReporter(&fakeAPI{}, t.TempDir()+"/missing", unchanged, logging.Default())

	report, err := reporter.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"cpuPercent", "diskFreeBytes", "websocketRttMs"} {
		if !slices.Contains(report.UnavailableMetrics, name) {
			t.Fatalf("%s was not marked unavailable: %v", name, report.UnavailableMetrics)
		}
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"cpuPercent":`, `"diskFreeBytes":`, `"websocketRttMs":`} {
		if strings.Contains(string(encoded), field) {
			t.Fatalf("an unavailable metric was serialized: %s", encoded)
		}
	}
	if !strings.Contains(string(encoded), `"handlerMetrics":{}`) {
		t.Fatalf("Server requires handlerMetrics to be an object: %s", encoded)
	}
}

func TestSendDoesNotReportWhenTheAgentCannotFillItsFigures(t *testing.T) {
	api := &fakeAPI{}
	failure := errors.New("spool unreadable")
	reporter := NewReporter(api, t.TempDir(), func(report protocol.DiagnosticReport) (protocol.DiagnosticReport, error) {
		return report, failure
	}, logging.Default())
	if err := reporter.Send(t.Context()); !errors.Is(err, failure) || len(api.reports) != 0 {
		t.Fatalf("err=%v reports=%d", err, len(api.reports))
	}
}

func TestParseIntervalBoundsTheRemoteValue(t *testing.T) {
	if interval, err := ParseInterval(nil); err != nil || interval != DefaultInterval {
		t.Fatalf("default interval=%s err=%v", interval, err)
	}
	for seconds, want := range map[float64]time.Duration{5: 5 * time.Second, 3600: time.Hour} {
		if interval, err := ParseInterval(map[string]any{IntervalSetting: seconds}); err != nil || interval != want {
			t.Fatalf("interval for %v seconds=%s err=%v", seconds, interval, err)
		}
	}
	for _, value := range []any{float64(4), float64(3601), 5.5, "30"} {
		if _, err := ParseInterval(map[string]any{IntervalSetting: value}); err == nil {
			t.Fatalf("%#v was accepted", value)
		}
	}
}
