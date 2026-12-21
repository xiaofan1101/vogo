package main

import (
	"errors"
	"testing"
	"time"
)

// 出错的语句也进统计：被挡到超时的探针写入要算「被挡住」，全部出错的那一类也要在报告里列出来。
func TestRecorderKeepsFailedRunsInTheStatistics(t *testing.T) {
	r := newRecorder()
	r.add("probe", 5*time.Millisecond, nil)
	r.add("probe", 30*time.Second, errors.New("canceling statement due to statement timeout"))
	r.add("broken", 10*time.Millisecond, errors.New("boom"))
	stats := r.stats(1)
	if len(stats) != 2 {
		t.Fatalf("stats = %+v, want both categories including the one that always failed", stats)
	}
	for _, stat := range stats {
		switch stat.Category {
		case "probe":
			if stat.Runs != 2 || stat.Errors != 1 || stat.Max < 30000 {
				t.Fatalf("probe stats = %+v, want the timed-out run counted with its 30 s", stat)
			}
		case "broken":
			if stat.Runs != 1 || stat.Errors != 1 {
				t.Fatalf("broken stats = %+v, want the failed run listed", stat)
			}
		}
	}
	p := &probe{rec: r, stop: make(chan struct{})}
	var res opResult
	p.finish(&res)
	if res.ProbeBlocked != 1 {
		t.Fatalf("blocked probes = %d, want the timed-out write counted", res.ProbeBlocked)
	}
}
