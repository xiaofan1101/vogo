package jobcenter

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"

	jobmodel "vogo/internal/model/jobcenter"
)

func TestUnavailableScheduledTargetIsSkippedWithoutHidingDatabaseErrors(t *testing.T) {
	for _, err := range []error{errJobUnavailable, errRuntimeEnvironmentUnavailable} {
		if !shouldSkipScheduledTriggerError(err) {
			t.Fatalf("unavailable scheduled target should advance without starving the tenant: %v", err)
		}
	}
	if shouldSkipScheduledTriggerError(errors.New("database unavailable")) {
		t.Fatal("database failures must still roll back the tenant scheduler transaction")
	}
}

func TestDueJobClaimUsesBoundedSkipLockedSelection(t *testing.T) {
	sql := strings.ToUpper(buildLockDueJobsSQL())
	for _, fragment := range []string{
		"STATUS='ENABLED'",
		"NEXT_TRIGGER_AT<=NOW()",
		"ORDER BY NEXT_TRIGGER_AT ASC,ID ASC",
		"FOR UPDATE SKIP LOCKED",
		"LIMIT $1",
	} {
		if !strings.Contains(sql, fragment) {
			t.Fatalf("due-job claim SQL missing %q: %s", fragment, sql)
		}
	}
}

func TestNextScheduledAtSupportsCronAndFixedSchedules(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	after := time.Date(2026, 8, 13, 9, 0, 0, 0, location)

	cronNext, err := NextScheduledAt(ScheduleSpec{
		Type: "cron", CronExpression: "0 */15 * * * *", Timezone: "Asia/Shanghai",
	}, after)
	if err != nil {
		t.Fatal(err)
	}
	if want := after.Add(15 * time.Minute); !cronNext.Equal(want) {
		t.Fatalf("cron next = %s, want %s", cronNext, want)
	}

	intervalNext, err := NextScheduledAt(ScheduleSpec{Type: "fixed_interval", IntervalSeconds: 30}, after)
	if err != nil {
		t.Fatal(err)
	}
	if want := after.Add(30 * time.Second); !intervalNext.Equal(want) {
		t.Fatalf("interval next = %s, want %s", intervalNext, want)
	}
}

func TestPlanMisfireHonorsPoliciesAndCatchUpLimit(t *testing.T) {
	location := time.UTC
	first := time.Date(2026, 8, 13, 1, 0, 0, 0, location)
	now := first.Add(5 * time.Minute)
	spec := ScheduleSpec{Type: "fixed_interval", IntervalSeconds: 60}

	fireOnce, next, err := PlanMisfire(spec, "fire_once", first, now, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(fireOnce) != 1 || !fireOnce[0].Equal(now) {
		t.Fatalf("unexpected fire-once plan: %#v", fireOnce)
	}
	if !next.After(now) {
		t.Fatalf("next time must advance beyond now: %s", next)
	}

	catchUp, next, err := PlanMisfire(spec, "catch_up", first, now, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(catchUp) != 3 {
		t.Fatalf("catch-up count = %d, want 3", len(catchUp))
	}
	if !next.After(now) {
		t.Fatalf("next time must advance beyond now: %s", next)
	}

	ignored, next, err := PlanMisfire(spec, "ignore", first, now, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ignored) != 0 || !next.After(now) {
		t.Fatalf("unexpected ignored plan: %#v next=%s", ignored, next)
	}
}

func TestPlanScheduledTickDistinguishesNormalLatenessFromMisfire(t *testing.T) {
	first := time.Date(2026, 8, 13, 1, 0, 0, 0, time.UTC)
	spec := ScheduleSpec{Type: "fixed_interval", IntervalSeconds: 60}
	grace := 2 * time.Second

	normal, next, err := PlanScheduledTick(spec, "ignore", first, first.Add(500*time.Millisecond), grace, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(normal) != 1 || !normal[0].Equal(first) || !next.Equal(first.Add(time.Minute)) {
		t.Fatalf("normal delayed tick was treated as misfire: due=%v next=%v", normal, next)
	}

	ignored, next, err := PlanScheduledTick(spec, "ignore", first, first.Add(3*time.Second), grace, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ignored) != 0 || !next.Equal(first.Add(time.Minute)) {
		t.Fatalf("late ignored misfire plan: due=%v next=%v", ignored, next)
	}

	fired, _, err := PlanScheduledTick(spec, "fire_once", first, first.Add(3*time.Second), grace, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(fired) != 1 || !fired[0].Equal(first.Add(3*time.Second)) {
		t.Fatalf("fire_once beyond grace must compensate now: %v", fired)
	}
}

func TestFixedDelayUsesCompletionTime(t *testing.T) {
	completedAt := time.Date(2026, 8, 13, 1, 2, 3, 0, time.UTC)
	next, err := NextAfterCompletion(ScheduleSpec{Type: "fixed_delay", IntervalSeconds: 45}, completedAt)
	if err != nil {
		t.Fatal(err)
	}
	if want := completedAt.Add(45 * time.Second); !next.Equal(want) {
		t.Fatalf("next = %s, want %s", next, want)
	}
}

func TestFixedDelayTerminalStatusesUseCompletionTime(t *testing.T) {
	completedAt := time.Date(2026, 8, 13, 1, 2, 3, 0, time.UTC)
	snapshot := gjson.New(map[string]any{"scheduleType": "fixed_delay", "intervalSeconds": 45})
	for _, status := range []string{jobmodel.ExecutionStatusSkipped, jobmodel.ExecutionStatusCancelled, jobmodel.ExecutionStatusTimedOut} {
		next, err := fixedDelayNextAfterTerminal(snapshot, "fixed_delay", status, completedAt)
		if err != nil {
			t.Fatal(err)
		}
		if next == nil || !next.Equal(completedAt.Add(45*time.Second)) {
			t.Fatalf("status %s next = %v", status, next)
		}
	}
	if next, err := fixedDelayNextAfterTerminal(snapshot, "manual", jobmodel.ExecutionStatusSucceeded, completedAt); err != nil || next != nil {
		t.Fatalf("manual execution must not advance the fixed-delay scheduler: next=%v err=%v", next, err)
	}
}

func TestScheduleValidationRejectsInvalidInputs(t *testing.T) {
	for _, spec := range []ScheduleSpec{
		{Type: "cron", CronExpression: "not-a-cron", Timezone: "Asia/Shanghai"},
		{Type: "cron", CronExpression: "0 * * * * *", Timezone: "Mars/Olympus"},
		{Type: "fixed_interval", IntervalSeconds: 0},
		{Type: "fixed_delay", IntervalSeconds: -1},
		{Type: "unknown"},
	} {
		if err := ValidateSchedule(spec); err == nil {
			t.Fatalf("expected validation error for %#v", spec)
		}
	}
}

// 修复前到期推进超过 maxMisfireAdvance 次就报错：租户停用 12 天后续费，一个每 10 秒运行的任务让整个租户的调度事务回滚，
// 下一轮还是它排在最前，调度永久卡住。现在直接从当前时间算下一次触发，补跑和立即触发策略照常生效。
func TestMisfireFarBehindJumpsToTheNextFutureTrigger(t *testing.T) {
	spec := ScheduleSpec{Type: "fixed_interval", IntervalSeconds: 10, Timezone: "Asia/Shanghai"}
	now := time.Now()
	first := now.Add(-12 * 24 * time.Hour)
	for policy, wantDue := range map[string]int{"ignore": 0, "fire_once": 1, "catch_up": 3} {
		due, next, err := PlanMisfire(spec, policy, first, now, 3)
		if err != nil {
			t.Fatalf("%s: a schedule far behind must not fail: %v", policy, err)
		}
		if !next.After(now) || next.After(now.Add(10*time.Second)) {
			t.Fatalf("%s: next trigger %s must be the first one after now %s", policy, next, now)
		}
		if len(due) != wantDue {
			t.Fatalf("%s: due = %d, want %d", policy, len(due), wantDue)
		}
	}
}

func TestCronPreviewUsesSchedulerTimezoneAndMinimumInterval(t *testing.T) {
	after := time.Date(2026, 12, 1, 0, 59, 59, 0, time.UTC)
	spec := ScheduleSpec{Type: "cron", CronExpression: "0 0 9 * * *", Timezone: "Asia/Shanghai"}
	times, err := previewCron(spec, after)
	if err != nil || len(times) != 5 || times[0] != "2026-12-01T09:00:00+08:00" || times[4] != "2026-12-05T09:00:00+08:00" {
		t.Fatalf("预览与调度时间不一致: %v %v", times, err)
	}
	spec.CronExpression = "*/5 * * * * *"
	if _, err = previewCron(spec, after); err == nil {
		t.Fatal("预览不应接受保存时会被拒绝的间隔")
	}
}
