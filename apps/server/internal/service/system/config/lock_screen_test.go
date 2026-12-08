package config

import (
	"testing"
	"vogo/internal/library/i18n"
)

// 租户设了自动锁屏时间时，用户只能选不超过它的时间且不能关闭；租户不自动锁屏时用户可以任选；选项之外的值一律拒绝。
func TestAutoLockMinutesAllowed(t *testing.T) {
	for _, tc := range []struct {
		tenant, minutes int
		ok              bool
	}{
		{0, 0, true},
		{0, 60, true},
		{0, 480, true},
		{0, 7, false},
		{0, 90, false},
		{240, 180, true},
		{240, 240, true},
		{240, 300, false},
		{15, 5, true},
		{15, 15, true},
		{15, 30, false},
		{15, 0, false},
		{15, -1, false},
	} {
		if got := AutoLockMinutesAllowed(tc.tenant, tc.minutes); got != tc.ok {
			t.Fatalf("tenant=%d minutes=%d: want %v, got %v", tc.tenant, tc.minutes, tc.ok, got)
		}
	}
}

// 提示文字里的时长与前端选项的写法一致：2 小时及以上的整小时写成小时，更短的写成分钟。
func TestAutoLockDuration(t *testing.T) {
	for minutes, want := range map[int]string{5: "5 分钟", 60: "60 分钟", 120: "2 小时", 480: "8 小时"} {
		if got := i18n.Text(i18n.ZhCN, AutoLockDuration(minutes).Key, AutoLockDuration(minutes).Params); got != want {
			t.Fatalf("%d minutes: want %q, got %q", minutes, want, got)
		}
	}
}
