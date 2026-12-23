package flowcenter

import (
	"testing"
	"time"
)

// 修复前流程编号里的日期按 UTC 生成，北京时间早上 8 点前发起的流程，编号显示成前一天。
func TestFlowNumberUsesTheSystemTimezone(t *testing.T) {
	previous := time.Local
	t.Cleanup(func() { time.Local = previous })
	time.Local = time.FixedZone("UTC+8", 8*60*60)

	got := buildFlowNumber(time.Date(2026, 5, 16, 23, 30, 0, 0, time.UTC), 42)

	if want := "FLOW20260517-42"; got != want {
		t.Fatalf("flow number = %q, want %q", got, want)
	}
}
