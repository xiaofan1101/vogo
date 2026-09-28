package notification

import (
	"testing"
	"time"
)

func TestNoticeHubDeliversOnlyToMatchingTenantAndUser(t *testing.T) {
	hub := newNoticeHub()
	matching, unsubscribeMatching := hub.subscribe("tenant-a", 10)
	defer unsubscribeMatching()
	other, unsubscribeOther := hub.subscribe("tenant-b", 10)
	defer unsubscribeOther()

	hub.publish("tenant-a", []int64{10})

	select {
	case <-matching:
	case <-time.After(time.Second):
		t.Fatal("matching subscriber did not receive notice")
	}
	select {
	case <-other:
		t.Fatal("notice leaked to another tenant")
	case <-time.After(20 * time.Millisecond):
	}
}
