package config

import "testing"

// 租户设了自动锁屏时间时，用户只能选不超过它的时间且不能关闭；租户不自动锁屏时用户可以任选；选项之外的值一律拒绝。
func TestAutoLockMinutesAllowed(t *testing.T) {
	for _, tc := range []struct {
		tenant, minutes int
		ok              bool
	}{
		{0, 0, true},
		{0, 60, true},
		{0, 7, false},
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
