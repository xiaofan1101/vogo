package dbmodel

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDeleteInBatchesWithinBudgetDrainsBacklog(t *testing.T) {
	ctx := context.Background()
	backlog := 250
	batches := 0
	deleted, drained, err := DeleteInBatchesWithinBudget(ctx, 100, time.Minute, func() (int64, error) {
		batches++
		removed := min(backlog, 100)
		backlog -= removed
		return int64(removed), nil
	})
	if err != nil || !drained || deleted != 250 || batches != 3 || backlog != 0 {
		t.Fatalf("drain = deleted %d drained %v batches %d backlog %d err %v", deleted, drained, batches, backlog, err)
	}

	batches = 0
	deleted, drained, err = DeleteInBatchesWithinBudget(ctx, 100, 0, func() (int64, error) {
		batches++
		return 100, nil
	})
	if err != nil || drained || batches != 1 || deleted != 100 {
		t.Fatalf("an exhausted budget must run exactly one batch and report the backlog, got batches %d deleted %d drained %v err %v", batches, deleted, drained, err)
	}

	failure := errors.New("boom")
	if _, _, err = DeleteInBatchesWithinBudget(ctx, 100, time.Minute, func() (int64, error) { return 0, failure }); !errors.Is(err, failure) {
		t.Fatalf("batch error must be returned, got %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	batches = 0
	if _, _, err = DeleteInBatchesWithinBudget(cancelled, 100, time.Minute, func() (int64, error) {
		batches++
		return 100, nil
	}); err == nil || batches != 0 {
		t.Fatalf("a cancelled context must stop before the next batch, got batches %d err %v", batches, err)
	}
}
