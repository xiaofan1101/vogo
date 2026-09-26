package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCronScheduleRestartDoesNotInventImmediateRun(t *testing.T) {
	now := time.Date(2026, 9, 27, 10, 0, 20, 0, time.UTC)
	due, next, err := planCronSchedule("0 * * * * *", 1, time.Time{}, now)
	if err != nil || !due.IsZero() || !next.Equal(now.Truncate(time.Minute).Add(time.Minute)) {
		t.Fatalf("startup must plan the next occurrence, got due=%v next=%v err=%v", due, next, err)
	}
}

func TestCronScheduleMisfireKeepsOriginalOccurrenceKey(t *testing.T) {
	now := time.Date(2026, 9, 27, 10, 15, 0, 0, time.UTC)
	first := now.Add(-10 * time.Minute)
	due, next, err := planCronSchedule("0 * * * * *", 1, first, now)
	if err != nil || !due.Equal(first) || !next.Equal(now.Add(time.Minute)) {
		t.Fatalf("catch-up must use persisted occurrence, got %v %v %v", due, next, err)
	}
	due, next, err = planCronSchedule("0 * * * * *", 0, first, now)
	if err != nil || !due.IsZero() || !next.Equal(now.Add(time.Minute)) {
		t.Fatalf("ignore policy must skip missed occurrences: %v %v %v", due, next, err)
	}
}

func TestCronRunRejectsChangedOrDeletedDefinition(t *testing.T) {
	definition := cronDefinition{Id: 12, DefinitionVersion: 2, Status: 1}
	run := cronExecution{TaskId: 12, DefinitionVersion: 2, TriggerKind: "scheduled"}
	if !cronRunMatchesDefinition(run, definition) {
		t.Fatal("current enabled definition rejected")
	}
	definition.DefinitionVersion++
	if cronRunMatchesDefinition(run, definition) {
		t.Fatal("run captured before a configuration change remained executable")
	}
	definition.DefinitionVersion = 2
	definition.Status = 2
	if cronRunMatchesDefinition(run, definition) {
		t.Fatal("disabled scheduled task remained executable")
	}
	run.TriggerKind = "manual"
	if !cronRunMatchesDefinition(run, definition) {
		t.Fatal("explicit manual execution of a disabled schedule should be allowed")
	}
	definition.Id = 0
	if cronRunMatchesDefinition(run, definition) {
		t.Fatal("deleted definition remained executable")
	}
}

func TestCronLeaseLossCancelsExecutingHandler(t *testing.T) {
	started := make(chan struct{})
	stopped := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := runCronHandlerWithLease(ctx, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		close(stopped)
		return ctx.Err()
	}, time.Millisecond, func(context.Context) error {
		<-started
		return errCronLeaseLost
	})
	if !errors.Is(err, errCronLeaseLost) {
		t.Fatalf("lost execution ownership was hidden: %v", err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("handler did not observe cancellation")
	}
}
