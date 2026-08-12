package jobcenter

import (
	"testing"
	"time"
)

func TestSelectAgentsSupportsAllRouteStrategies(t *testing.T) {
	now := time.Now()
	agents := []AgentCandidate{
		{ID: 1, Online: true, Capacity: 2, AvailableSlots: 1, Running: 1, DispatchCount: 9, LastAssignedAt: now.Add(-time.Minute)},
		{ID: 2, Online: true, Capacity: 4, AvailableSlots: 4, Running: 0, DispatchCount: 2, LastAssignedAt: now.Add(-time.Hour)},
		{ID: 3, Online: true, Capacity: 2, AvailableSlots: 0, Running: 2, DispatchCount: 1, LastAssignedAt: now.Add(-time.Second)},
	}

	assertIDs(t, SelectAgents("first", agents, "", 0), 1)
	assertIDs(t, SelectAgents("last", agents, "", 0), 3)
	assertIDs(t, SelectAgents("round_robin", agents, "", 4), 2)
	assertIDs(t, SelectAgents("lfu", agents, "", 0), 3)
	assertIDs(t, SelectAgents("lru", agents, "", 0), 2)
	assertIDs(t, SelectAgents("busyover", agents, "", 0), 2)
	assertIDs(t, SelectAgents("failover", agents, "", 0), 1)
	assertIDs(t, SelectAgents("sharding_broadcast", agents, "", 0), 1, 2, 3)

	first := SelectAgents("consistent_hash", agents, "customer-42", 0)
	second := SelectAgents("consistent_hash", agents, "customer-42", 99)
	if len(first) != 1 || len(second) != 1 || first[0].ID != second[0].ID {
		t.Fatalf("consistent hash must be stable: %#v %#v", first, second)
	}
}

func TestBusyoverUsesReportedAvailableSlots(t *testing.T) {
	agents := []AgentCandidate{
		{ID: 1, Online: true, Capacity: 100, Running: 0, AvailableSlots: 1},
		{ID: 2, Online: true, Capacity: 2, Running: 1, AvailableSlots: 2},
	}
	assertIDs(t, SelectAgents("busyover", agents, "", 0), 2)
}

func TestRoundRobinAdvancesFairlyAcrossConsecutiveTriggers(t *testing.T) {
	agents := []AgentCandidate{
		{ID: 11, Online: true, AvailableSlots: 1},
		{ID: 22, Online: true, AvailableSlots: 1},
		{ID: 33, Online: true, AvailableSlots: 1},
	}

	want := []int64{11, 22, 33, 11, 22, 33}
	for cursor, wantID := range want {
		selected := SelectAgents("round_robin", agents, "", uint64(cursor))
		if len(selected) != 1 || selected[0].ID != wantID {
			t.Fatalf("cursor %d selected %#v, want agent %d", cursor, selected, wantID)
		}
	}
}

func TestSelectAgentsExcludesOfflineAndDrainingAgents(t *testing.T) {
	agents := []AgentCandidate{
		{ID: 1, Capacity: 2, Online: true},
		{ID: 2, Capacity: 2, Online: false},
		{ID: 3, Capacity: 2, Online: true, Draining: true},
	}
	assertIDs(t, SelectAgents("sharding_broadcast", agents, "", 0), 1)
}

func TestSelectAgentsReturnsNoCandidateWhenEveryAgentIsUnavailable(t *testing.T) {
	agents := []AgentCandidate{{ID: 1, Online: false}, {ID: 2, Online: true, Draining: true}}
	if got := SelectAgents("first", agents, "", 0); len(got) != 0 {
		t.Fatalf("unexpected candidates: %#v", got)
	}
}

func TestSelectRetryAgentReevaluatesFailoverAndBusyover(t *testing.T) {
	agents := []AgentCandidate{
		{ID: 1, Online: true, AvailableSlots: 3, Running: 0},
		{ID: 2, Online: true, AvailableSlots: 1, Running: 1},
		{ID: 3, Online: true, AvailableSlots: 5, Running: 0},
	}
	if got := SelectRetryAgent("failover", agents, 1); got != 2 {
		t.Fatalf("failover retry selected %d, want the first different Agent", got)
	}
	if got := SelectRetryAgent("busyover", agents, 1); got != 3 {
		t.Fatalf("busyover retry selected %d, want current least busy Agent", got)
	}
	if got := SelectRetryAgent("first", agents, 1); got != 0 {
		t.Fatalf("non dynamic retry strategy selected %d", got)
	}
}

func assertIDs(t *testing.T, got []AgentCandidate, want ...int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("ids length = %d, want %d (%#v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i].ID != want[i] {
			t.Fatalf("id[%d] = %d, want %d", i, got[i].ID, want[i])
		}
	}
}
