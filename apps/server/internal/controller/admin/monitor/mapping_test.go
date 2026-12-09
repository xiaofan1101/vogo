package monitor

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/model"
)

func TestServerInfoMappingPreservesDiagnostics(t *testing.T) {
	response := mapServerInfoOutput(&model.ServerInfoOutput{
		Os:       model.OsInfo{Hostname: "host-a", Os: "linux", Arch: "amd64"},
		Runtime:  model.RuntimeInfo{GoVersion: "go1.x", GoroutineNum: 7, CpuNum: 4, Uptime: 99},
		Cpu:      model.CpuInfo{Available: true, UsagePercent: 12.5},
		Database: model.DatabaseInfo{Available: true, OpenConnections: 3, WaitDurationMs: 4},
		SlowRequests: model.SlowRequestInfo{Available: true, ThresholdMs: 500, Count: 1, Items: []model.SlowRequestItem{{
			Method: "GET", Url: "/admin/test", Status: 200, Duration: 600, Username: "alice", CreatedAt: gtime.NewFromTime(time.Date(2026, 12, 9, 11, 30, 47, 0, time.FixedZone("", 8*3600))),
		}}},
	})
	if response.Os.Hostname != "host-a" || response.Runtime.GoroutineNum != 7 || !response.Cpu.Available || response.Database.OpenConnections != 3 {
		t.Fatalf("server diagnostics mapping lost fields: %+v", response)
	}
	if response.SlowRequests.Count != 1 || len(response.SlowRequests.Items) != 1 || response.SlowRequests.Items[0].Url != "/admin/test" || response.SlowRequests.Items[0].CreatedAt != "2026-12-09T03:30:47Z" {
		t.Fatalf("slow request mapping lost fields: %+v", response.SlowRequests)
	}
}
