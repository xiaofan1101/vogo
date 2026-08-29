package jobcenter

import (
	"testing"
	"time"
)

func TestExecutionLogSubscribersAreIsolatedAndUnsubscribed(t *testing.T) {
	service := &Service{}
	events, unsubscribe := service.subscribeExecutionLogs("tenant-a", 101)
	other, unsubscribeOther := service.subscribeExecutionLogs("tenant-a", 202)
	defer unsubscribeOther()

	service.notifyExecutionLogs("tenant-a", 101)
	select {
	case <-events:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("matching execution subscriber was not notified")
	}
	select {
	case <-other:
		t.Fatal("another execution subscriber received a foreign notification")
	default:
	}

	unsubscribe()
	service.notifyExecutionLogs("tenant-a", 101)
	select {
	case <-events:
		t.Fatal("unsubscribed execution subscriber still received a notification")
	default:
	}
}
