package servernode

import (
	"testing"
	"time"

	"vogo/internal/library/envelope"
)

func TestProbeStateUsesDatabaseTimeAndElapsedTime(t *testing.T) {
	for _, skew := range []time.Duration{-time.Hour, time.Hour} {
		sampled := time.Now()
		// 模拟数据库时钟与读取进程相差一小时。入库时间和租约都按数据库时间记录。
		dbNow := sampled.UTC().Add(skew)
		n := Node{
			Online: true, LeaseUntil: dbNow.Add(time.Hour),
			Probe:       envelope.ProbeResult{Status: envelope.ProbeOK, Ref: "current", At: dbNow},
			databaseNow: dbNow, sampledAt: sampled,
		}
		if got := n.ProbeState("current"); got != envelope.ProbeOK {
			t.Fatalf("fresh report with clock skew %s: %s", skew, got)
		}
		n.sampledAt = sampled.Add(-131 * time.Second)
		if got := n.ProbeState("current"); got != "expired" {
			t.Fatalf("cached report outlived its validity window: %s", got)
		}
		n.sampledAt = sampled.Add(-20 * time.Second)
		n.LeaseUntil = dbNow.Add(15 * time.Second)
		if got := n.ProbeState("current"); got != "expired" {
			t.Fatalf("cached report outlived its lease: %s", got)
		}
	}
}
