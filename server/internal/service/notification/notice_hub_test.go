package notification

import (
	"strings"
	"testing"
	"time"
)

func TestNoticeHubDeliversOnlyToMatchingTenantAndUser(t *testing.T) {
	hub := newNoticeHub(maxInboxStreamsPerUser, maxInboxStreamsPerTenant, maxInboxStreams)
	matching, unsubscribeMatching, err := hub.subscribe("tenant-a", 10)
	if err != nil {
		t.Fatal(err)
	}
	defer unsubscribeMatching()
	other, unsubscribeOther, err := hub.subscribe("tenant-b", 10)
	if err != nil {
		t.Fatal(err)
	}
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

// 每个账号在本进程内的推送连接有上限，超出直接拒绝；关掉一个后可以再连。
func TestNoticeHubLimitsStreamsPerAccount(t *testing.T) {
	hub := newNoticeHub(2, 10, 10)
	_, first, err := hub.subscribe("tenant-a", 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := hub.subscribe("tenant-a", 10); err != nil {
		t.Fatal(err)
	}
	if _, _, err := hub.subscribe("tenant-a", 10); err == nil || !strings.Contains(err.Error(), "推送连接过多") {
		t.Fatalf("streams beyond the per-account limit must be rejected, got %v", err)
	}
	if _, unsubscribe, err := hub.subscribe("tenant-b", 10); err != nil {
		t.Fatalf("the same user ID in another tenant is another account, got %v", err)
	} else {
		unsubscribe()
	}
	first()
	first()
	if _, _, err := hub.subscribe("tenant-a", 10); err != nil {
		t.Fatalf("a closed stream must free its place exactly once, got %v", err)
	}
	if _, _, err := hub.subscribe("tenant-a", 10); err == nil {
		t.Fatal("unsubscribing twice must not free two places")
	}
}

// 每个租户的推送连接有上限，一个租户占不满全进程的连接；断开后名额只归还一次，其他租户不受影响。
func TestNoticeHubLimitsStreamsPerTenant(t *testing.T) {
	hub := newNoticeHub(5, 3, 10)
	unsubscribes := make([]func(), 0, 3)
	for userID := range int64(3) {
		_, unsubscribe, err := hub.subscribe("tenant-a", userID+1)
		if err != nil {
			t.Fatal(err)
		}
		unsubscribes = append(unsubscribes, unsubscribe)
	}
	if _, _, err := hub.subscribe("tenant-a", 9); err == nil || !strings.Contains(err.Error(), "本租户推送连接过多") {
		t.Fatalf("streams beyond the per-tenant limit must be rejected, got %v", err)
	}
	if _, unsubscribe, err := hub.subscribe("tenant-b", 9); err != nil {
		t.Fatalf("another tenant must still connect, got %v", err)
	} else {
		unsubscribe()
	}
	unsubscribes[0]()
	unsubscribes[0]()
	if _, _, err := hub.subscribe("tenant-a", 9); err != nil {
		t.Fatalf("a closed stream must return its place to the tenant, got %v", err)
	}
	if _, _, err := hub.subscribe("tenant-a", 10); err == nil {
		t.Fatal("unsubscribing twice must not return two places to the tenant")
	}
	for _, unsubscribe := range unsubscribes[1:] {
		unsubscribe()
	}
	if hub.total != 1 || hub.tenants["tenant-a"] != 1 || len(hub.tenants) != 1 || len(hub.subscribers) != 1 {
		t.Fatalf("counters must match the open streams, got total=%d tenants=%v subscribers=%d", hub.total, hub.tenants, len(hub.subscribers))
	}
}

// 进程内推送连接总数有上限，所有账号共用；连接断开后名额归还。
func TestNoticeHubLimitsTotalStreams(t *testing.T) {
	hub := newNoticeHub(5, 3, 3)
	unsubscribes := make([]func(), 0, 3)
	for userID := range int64(3) {
		_, unsubscribe, err := hub.subscribe("tenant-a", userID+1)
		if err != nil {
			t.Fatal(err)
		}
		unsubscribes = append(unsubscribes, unsubscribe)
	}
	if _, _, err := hub.subscribe("tenant-b", 1); err == nil || !strings.Contains(err.Error(), "当前推送连接较多") {
		t.Fatalf("streams beyond the process limit must be rejected, got %v", err)
	}
	unsubscribes[0]()
	if _, _, err := hub.subscribe("tenant-b", 1); err != nil {
		t.Fatalf("a closed stream must return its place to the process, got %v", err)
	}
}
