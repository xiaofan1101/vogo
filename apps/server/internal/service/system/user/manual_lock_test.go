package user

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
)

func TestValidateManualUserLock(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	future := gtime.NewFromTime(now.Add(time.Hour))
	past := gtime.NewFromTime(now.Add(-time.Second))

	if err := ValidateManualUserLock(now, 10, 10, future); err == nil {
		t.Fatal("current user must not be allowed to lock itself")
	}
	for _, lockedUntil := range []*gtime.Time{nil, gtime.NewFromTime(now), past} {
		if err := ValidateManualUserLock(now, 10, 11, lockedUntil); err == nil {
			t.Fatalf("non-future locked_until must be rejected: %v", lockedUntil)
		}
	}
	if err := ValidateManualUserLock(now, 10, 11, future); err != nil {
		t.Fatalf("future locked_until must be accepted: %v", err)
	}
}
