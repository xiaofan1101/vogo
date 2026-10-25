package cron

import (
	"slices"
	"testing"
	"time"
)

func TestCronHandlersListRegisteredTargets(t *testing.T) {
	handlers := CronEngine().Handlers()
	if !slices.IsSorted(handlers) || !slices.Contains(handlers, "cleanExpiredLogs") || !slices.Contains(handlers, "export_task_process") {
		t.Fatalf("handlers must list every registered target in order, got %v", handlers)
	}
}

func TestCronPreviewListsUpcomingTriggers(t *testing.T) {
	now := time.Date(2026, 10, 25, 8, 0, 30, 0, time.Local)
	times, err := previewCronSchedule("0 */15 * * * *", now, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-10-25 08:15:00", "2026-10-25 08:30:00", "2026-10-25 08:45:00"}
	if !slices.Equal(times, want) {
		t.Fatalf("preview = %v, want %v", times, want)
	}
	if _, err := previewCronSchedule("not a cron", now, 3); err == nil {
		t.Fatal("an invalid expression must be rejected")
	}
}
