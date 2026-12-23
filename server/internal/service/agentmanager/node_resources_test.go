package agentmanager

import (
	"strings"
	"testing"
	"time"

	"vogo-agent-hostdisk"

	agentmodel "vogo/internal/model/agentmanager"
)

func pointerTo[T any](value T) *T { return &value }

// Agent 在租户的机器上，上报的数字不可信：不合理的整份拒绝，不能进库、画到图上。
func TestValidHostFiguresRejectsImpossibleNumbers(t *testing.T) {
	disk := hostdisk.Disk{MountPoint: "/", Device: "/dev/sda1", FSType: "ext4", Total: 100, Used: 40, UsedPercent: 42.1}
	broken := func(change func(*hostdisk.Disk)) agentmodel.DiagnosticReport {
		changed := disk
		change(&changed)
		return agentmodel.DiagnosticReport{HostDisks: []hostdisk.Disk{changed}}
	}
	cases := []struct {
		name   string
		report agentmodel.DiagnosticReport
		want   bool
	}{
		{"什么都没采到", agentmodel.DiagnosticReport{}, true},
		{"正常", agentmodel.DiagnosticReport{HostCpuPercent: pointerTo(100.0), HostMemoryTotal: pointerTo(int64(8)), HostMemoryUsed: pointerTo(int64(8)), HostDisks: []hostdisk.Disk{disk}}, true},
		{"CPU 超过 100%", agentmodel.DiagnosticReport{HostCpuPercent: pointerTo(500.0)}, false},
		{"CPU 是负数", agentmodel.DiagnosticReport{HostCpuPercent: pointerTo(-1.0)}, false},
		{"内存只有总量", agentmodel.DiagnosticReport{HostMemoryTotal: pointerTo(int64(8))}, false},
		{"内存只有已用", agentmodel.DiagnosticReport{HostMemoryUsed: pointerTo(int64(8))}, false},
		{"内存已用大于总量", agentmodel.DiagnosticReport{HostMemoryTotal: pointerTo(int64(8)), HostMemoryUsed: pointerTo(int64(9))}, false},
		{"内存总量为 0", agentmodel.DiagnosticReport{HostMemoryTotal: pointerTo(int64(0)), HostMemoryUsed: pointerTo(int64(0))}, false},
		{"分区太多", agentmodel.DiagnosticReport{HostDisks: make([]hostdisk.Disk, hostdisk.MaxDisks+1)}, false},
		{"分区没有挂载点", broken(func(d *hostdisk.Disk) { d.MountPoint = "" }), false},
		{"分区已用大于总量", broken(func(d *hostdisk.Disk) { d.Used = 101 }), false},
		{"分区已用是负数", broken(func(d *hostdisk.Disk) { d.Used = -1 }), false},
		{"分区使用率超过 100%", broken(func(d *hostdisk.Disk) { d.UsedPercent = 101 }), false},
		{"挂载点超长", broken(func(d *hostdisk.Disk) { d.MountPoint = strings.Repeat("长", hostdisk.MaxTextLength+1) }), false},
		{"挂载点正好到上限", broken(func(d *hostdisk.Disk) { d.MountPoint = strings.Repeat("长", hostdisk.MaxTextLength) }), true},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			if got := validHostFigures(item.report); got != item.want {
				t.Fatalf("valid = %v, want %v", got, item.want)
			}
		})
	}
}

func TestNodeResourcesGoStale(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		status   string
		age      time.Duration
		interval time.Duration
		want     bool
	}{
		{"在线且刚上报", "online", 30 * time.Second, 30 * time.Second, false},
		{"排空中照样上报", "draining", 30 * time.Second, 30 * time.Second, false},
		{"离线的一律过期", "offline", time.Second, 30 * time.Second, true},
		{"正好 5 分钟", "online", 5 * time.Minute, 30 * time.Second, false},
		{"超过 5 分钟", "online", 5*time.Minute + time.Second, 30 * time.Second, true},
		{"间隔 1 小时漏一次不算", "online", 2 * time.Hour, time.Hour, false},
		{"间隔 1 小时漏两次", "online", 2*time.Hour + time.Second, time.Hour, true},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			if got := nodeResourcesStale(item.status, now.Add(-item.age), item.interval, now); got != item.want {
				t.Fatalf("stale = %v, want %v", got, item.want)
			}
		})
	}
}
