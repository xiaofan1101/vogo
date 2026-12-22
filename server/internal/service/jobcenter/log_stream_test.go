package jobcenter

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestExecutionLogSubscribersAreIsolatedAndUnsubscribed(t *testing.T) {
	service := &Service{configSvc: Default().configSvc}
	events, unsubscribe, err := service.subscribeExecutionLogs("tenant-a", 1, 101)
	if err != nil {
		t.Fatal(err)
	}
	other, unsubscribeOther, err := service.subscribeExecutionLogs("tenant-a", 1, 202)
	if err != nil {
		t.Fatal(err)
	}
	defer unsubscribeOther()

	service.notifyExecutionLogs(context.Background(), "tenant-a", 101)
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
	service.notifyExecutionLogs(context.Background(), "tenant-a", 101)
	select {
	case <-events:
		t.Fatal("unsubscribed execution subscriber still received a notification")
	default:
	}
}

// 执行日志推送是长连接：每个账号、每个租户和本进程的连接数都有上限，到上限直接拒绝；断开后归还名额，重复取消只归还一次。
func TestExecutionLogStreamsAreLimitedPerAccountTenantAndProcess(t *testing.T) {
	hub := executionLogHub{maxPerUser: 2, maxPerTenant: 3, maxTotal: 4}
	subscribe := func(tenant string, user int64) (func(), error) {
		_, unsubscribe, err := hub.subscribe(tenant, user, 101)
		return unsubscribe, err
	}
	first, err := subscribe("tenant-a", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = subscribe("tenant-a", 1); err != nil {
		t.Fatal(err)
	}
	if _, err = subscribe("tenant-a", 1); err == nil || !strings.Contains(err.Error(), "连接过多") {
		t.Fatalf("an account beyond its stream limit must be rejected, got %v", err)
	}
	if _, err = subscribe("tenant-a", 2); err != nil {
		t.Fatalf("another account in the tenant must still connect, got %v", err)
	}
	if _, err = subscribe("tenant-a", 3); err == nil || !strings.Contains(err.Error(), "连接较多") {
		t.Fatalf("a tenant beyond its stream limit must be rejected, got %v", err)
	}
	if _, err = subscribe("tenant-b", 1); err != nil {
		t.Fatalf("another tenant must still connect, got %v", err)
	}
	if _, err = subscribe("tenant-c", 1); err == nil || !strings.Contains(err.Error(), "连接较多") {
		t.Fatalf("the process beyond its stream limit must be rejected, got %v", err)
	}
	first()
	first()
	if _, err = subscribe("tenant-c", 1); err != nil {
		t.Fatalf("a closed stream must return its slot, got %v", err)
	}
	if _, err = subscribe("tenant-c", 1); err == nil {
		t.Fatal("cancelling the same stream twice must return its slot only once")
	}
}

// 其他 Server 节点收到 Agent 日志时发来的通知，转给本节点看这次执行的推送连接；格式不对的通知忽略。
func TestExecutionLogEventsFromOtherNodesReachLocalSubscribers(t *testing.T) {
	service := &Service{configSvc: Default().configSvc}
	events, unsubscribe, err := service.subscribeExecutionLogs("tenant-a", 1, 202)
	if err != nil {
		t.Fatal(err)
	}
	defer unsubscribe()
	payload, _ := json.Marshal(executionLogEvent{TenantId: "tenant-a", ExecutionId: 202})
	service.handleExecutionLogEvent(context.Background(), payload)
	select {
	case <-events:
	case <-time.After(time.Second):
		t.Fatal("a notification from another node must reach the local stream")
	}
	service.handleExecutionLogEvent(context.Background(), json.RawMessage(`{"tenantId":"tenant-a"}`))
	other, _ := json.Marshal(executionLogEvent{TenantId: "tenant-b", ExecutionId: 202})
	service.handleExecutionLogEvent(context.Background(), other)
	select {
	case <-events:
		t.Fatal("malformed or other-tenant notifications must not reach the stream")
	case <-time.After(50 * time.Millisecond):
	}
}
