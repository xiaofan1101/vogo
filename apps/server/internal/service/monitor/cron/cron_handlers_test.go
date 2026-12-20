package cron

import (
	"slices"
	"testing"
	"time"
)

func TestCronHandlersListRegisteredTargets(t *testing.T) {
	handlers := Default().Handlers("default")
	if !slices.IsSorted(handlers) || !slices.Contains(handlers, "cleanExpiredLogs") || !slices.Contains(handlers, "export_task_process") {
		t.Fatalf("handlers must list every registered target in order, got %v", handlers)
	}
	// 租户不能执行平台级函数，可选列表里也不列出，避免选了也保存不了。
	for _, name := range Default().Handlers("tenant_a") {
		if isGlobalCronFunc(name) {
			t.Fatalf("tenants must not be offered the platform handler %s", name)
		}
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

// 编辑时输入到一半的表达式不是错误，只是还不能预览。
func TestCronPreviewReportsInvalidExpressionsWithoutFailing(t *testing.T) {
	if times, valid := NewCronService().Preview("0 */15"); valid || len(times) != 0 {
		t.Fatalf("an incomplete expression must be reported as invalid, got %v %v", times, valid)
	}
	if times, valid := NewCronService().Preview("0 0 * * * *"); !valid || len(times) == 0 {
		t.Fatalf("a valid expression must list upcoming triggers, got %v %v", times, valid)
	}
}
