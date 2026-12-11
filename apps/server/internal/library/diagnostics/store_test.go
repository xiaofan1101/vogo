package diagnostics

import (
	"testing"
	"time"

	"vogo/internal/test/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func TestDisplayStatusShowsExpiredOnlyForUnfinishedRecordsPastTheDeadline(t *testing.T) {
	createdAt := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	deadline := DeadlineFor(createdAt, []ProfileType{ProfileCPU, ProfileMutex, ProfileHeap}, 30)
	if want := createdAt.Add(PickupTimeout + UploadTimeout + 30*time.Second); !deadline.Equal(want) {
		t.Fatalf("cpu deadline = %s, want %s", deadline, want)
	}
	if snapshot := DeadlineFor(createdAt, []ProfileType{ProfileHeap, ProfileGoroutine}, 30); !snapshot.Equal(createdAt.Add(PickupTimeout + UploadTimeout)) {
		t.Fatalf("heap deadline = %s, want no collection window", snapshot)
	}
	after := deadline.Add(time.Second)
	for status, want := range map[Status]Status{
		StatusPending: StatusExpired, StatusCollecting: StatusExpired, StatusDone: StatusDone, StatusFailed: StatusFailed,
	} {
		record := Record{Status: status, Deadline: deadline}
		if got := record.DisplayStatus(after); got != want {
			t.Fatalf("%s past the deadline displays %s, want %s", status, got, want)
		}
		if record.InFlight(after) {
			t.Fatalf("%s past the deadline must not count as in flight", status)
		}
	}
	if !(Record{Status: StatusPending, Deadline: deadline}).InFlight(createdAt) {
		t.Fatal("a pending record before its deadline is in flight")
	}
}
