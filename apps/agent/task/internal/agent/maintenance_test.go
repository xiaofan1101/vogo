package agent

import (
	"context"
	"testing"
	"time"

	"vogo-task-agent/internal/executor"
	"vogo-task-agent/internal/protocol"
)

// shortenMaintenanceRetry makes reports refused for tenant maintenance retry
// quickly during the test.
func shortenMaintenanceRetry(t *testing.T) {
	t.Helper()
	previous := maintenanceRetryDelay
	maintenanceRetryDelay = 20 * time.Millisecond
	t.Cleanup(func() { maintenanceRetryDelay = previous })
}

// While the tenant is in maintenance the Server refuses renewals; the Agent
// must keep the task running instead of cancelling it when its local lease
// runs out, because the Server extends the lease when maintenance ends.
func TestRenewKeepsTasksRunningWhileTenantInMaintenance(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.renewErr = tenantMaintenanceError()
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	manager.leaseTTL = time.Minute
	attemptCtx, cancelAttempt := context.WithCancel(context.Background())
	defer cancelAttempt()
	manager.running["running"] = &runningAttempt{
		spec:   protocol.TaskSpec{AttemptID: "running", LeaseToken: "lease-a"},
		cancel: cancelAttempt, leaseExpires: time.Now().Add(-time.Second), active: true,
	}

	manager.renew(context.Background())
	manager.cancelExpiredLeases(time.Now())

	if attemptCtx.Err() != nil {
		t.Fatal("a renewal refused for tenant maintenance cancelled the running task")
	}
	manager.mu.Lock()
	held := manager.running["running"].leaseExpires
	manager.mu.Unlock()
	if !held.After(time.Now().Add(50 * time.Second)) {
		t.Fatalf("the local lease must be held one lease ahead during maintenance, got %s", held)
	}
}

// Registration, the start acknowledgement and the completion refused for
// tenant maintenance are retried until maintenance ends: the task runs once,
// its completion is delivered once and nothing moves to the dead-letter
// directory. A start deferred by maintenance does not inherit the claim-time
// deadline, and reports the time of the accepted retry as its start.
func TestReportsRefusedForTenantMaintenanceAreRetriedUntilAccepted(t *testing.T) {
	shortenMaintenanceRetry(t)
	claimDeadline := time.Now().Add(-time.Second)
	api := newFakeAPI(protocol.TaskSpec{
		ExecutionID: "execution-a", JobID: "job-a", AttemptID: "attempt-a", LeaseToken: "lease-a",
		HandlerName: "fake", TimeoutSeconds: 3, DeadlineAt: &claimDeadline, LeaseExpiresAt: time.Now().Add(time.Second),
	})
	api.registerErrors = []error{tenantMaintenanceError(), tenantMaintenanceError()}
	api.startErrors = []error{tenantMaintenanceError(), tenantMaintenanceError()}
	api.completeErrors = []error{tenantMaintenanceError(), tenantMaintenanceError()}
	registry := executor.NewEmptyRegistry()
	registry.Register("fake", fakeHandler{})
	manager, err := NewManager(testOptions(t, api, registry))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	_ = manager.Run(ctx)

	stats, err := manager.completionOutbox.Stats()
	if err != nil {
		t.Fatal(err)
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.registerCalls != 3 || api.startCalls != 3 || api.completeCalls != 3 {
		t.Fatalf("each refused report must be retried until accepted: register=%d start=%d complete=%d",
			api.registerCalls, api.startCalls, api.completeCalls)
	}
	if api.lastComplete.Status != protocol.StatusSucceeded || stats.Pending != 0 || stats.DeadLetter != 0 {
		t.Fatalf("the completion must be delivered once and acknowledged, got status=%s stats=%+v", api.lastComplete.Status, stats)
	}
	if !api.startedAt[2].After(api.startedAt[0]) {
		t.Fatalf("a deferred start must report the time of the accepted retry: %v", api.startedAt)
	}
}
