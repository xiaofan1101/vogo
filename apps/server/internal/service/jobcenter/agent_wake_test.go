package jobcenter

import (
	"context"
	"errors"
	"testing"
	"time"

	"vogo/internal/library/tenancy"
)

func woken(wake <-chan struct{}) bool {
	select {
	case <-wake:
		return true
	default:
		return false
	}
}

func TestAgentWakeReachesOnlyWaitersOfTheSameTopic(t *testing.T) {
	var hub agentWakeHub
	first, stopFirst := hub.watch(assignmentTopic("tenant-a", 1))
	second, stopSecond := hub.watch(assignmentTopic("tenant-a", 1))
	otherEnvironment, stopEnvironment := hub.watch(assignmentTopic("tenant-a", 2))
	commands, stopCommands := hub.watch(commandTopic("tenant-a"))
	defer stopSecond()
	defer stopEnvironment()
	defer stopCommands()

	hub.wake(assignmentTopic("tenant-a", 1))
	hub.wake(assignmentTopic("tenant-a", 1))

	if !woken(first) || !woken(second) {
		t.Fatal("every waiter of the environment must be woken")
	}
	if woken(first) || woken(otherEnvironment) || woken(commands) {
		t.Fatal("a waiter must keep at most one pending wake, and other topics must stay asleep")
	}
	stopFirst()
	hub.wake(assignmentTopic("tenant-a", 1))
	if woken(first) || !woken(second) {
		t.Fatal("a waiter that stopped watching must not be woken any more")
	}
}

// 提交前唤醒的话，等待方查不到还没提交的任务，又要等到兜底间隔。
func TestAgentsAreWokenAfterTheTransactionCommits(t *testing.T) {
	service := &Service{}
	wake, stop := service.agentWakes.watch(assignmentTopic("tenant-a", 1))
	defer stop()
	ctx, runAfterCommit := tenancy.WithAfterCommitHooks(context.Background())

	service.notifyAgents(ctx, assignmentTopic("tenant-a", 1))
	service.notifyAgents(ctx, assignmentTopic("tenant-a", 1))
	if woken(wake) {
		t.Fatal("waiters must sleep until the transaction commits")
	}
	runAfterCommit(ctx)

	if !woken(wake) {
		t.Fatal("waiters must be woken once the transaction has committed")
	}
	if topics := service.agentWakes.takeOutbox(); len(topics) != 1 {
		t.Fatalf("repeated changes must be sent to other nodes once, got %v", topics)
	}
}

func TestWaitForAgentWake(t *testing.T) {
	const quick, long = 30 * time.Millisecond, 10 * time.Second
	wake := make(chan struct{}, 1)

	wake <- struct{}{}
	startedAt := time.Now()
	if err := waitForAgentWake(context.Background(), wake, startedAt.Add(quick), long); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(startedAt); elapsed < quick || elapsed > long/2 {
		t.Fatalf("a wake must end the wait, but not before the minimum gap: %s", elapsed)
	}
	if err := waitForAgentWake(context.Background(), wake, time.Now(), quick); err != nil {
		t.Fatalf("without a wake the wait must end at the fallback interval: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitForAgentWake(ctx, wake, time.Now(), long); !errors.Is(err, context.Canceled) {
		t.Fatalf("a closed connection must end the wait, got %v", err)
	}
}
