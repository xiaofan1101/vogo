package queueops

import (
	"slices"
	"strings"
	"testing"
)

func TestQueueActionCapabilitiesFollowSourceStateMachines(t *testing.T) {
	if !canRetryQueueStatus(QueueAttachment, "failed") || canRetryQueueStatus(QueueExport, "succeeded") {
		t.Fatal("retry capabilities do not match source state machines")
	}
	if !canCancelQueueStatus(QueueExport, "running") || canCancelQueueStatus(QueueMonitorDelivery, "sent") {
		t.Fatal("cancel capabilities do not match source state machines")
	}
	if canRetryQueueStatus("unknown", "failed") || canCancelQueueStatus("unknown", "queued") {
		t.Fatal("unknown queues must not expose actions")
	}
	// 任务中心的执行记录与告警投递只在任务中心处理。
	for _, queue := range []string{"job_execution", "job_alert_event"} {
		if slices.Contains(businessQueues, queue) || canRetryQueueStatus(queue, "failed") || canCancelQueueStatus(queue, "queued") {
			t.Fatalf("%s belongs to the task center, not the business queue", queue)
		}
	}
}

func TestSafeQueueErrorRemovesCredentialsAndURLQuery(t *testing.T) {
	got := safeQueueError("request https://user:secret@example.com/hook?token=secret#fragment failed with token=abc")
	for _, secret := range []string{"user:secret", "token=secret", "#fragment", "token=abc"} {
		if strings.Contains(got, secret) {
			t.Fatalf("safe error leaked %q: %q", secret, got)
		}
	}
	if !strings.Contains(got, "[REDACTED URL]") && !strings.Contains(got, "https://example.com/hook") {
		t.Fatalf("safe error must retain a safe endpoint marker: %q", got)
	}
}

// 上传中的附件记录还要等上传完成登记，取消后已上传的对象会成为孤儿；失败的告警投递仍会自动重试，要能取消止损。
func TestQueueCancelRulesMatchWorkerBehavior(t *testing.T) {
	if canCancelQueueStatus(QueueAttachment, "provisioning") {
		t.Fatal("an upload in progress must not be cancellable")
	}
	if !canCancelQueueStatus(QueueMonitorDelivery, "failed") {
		t.Fatal("a failed alert delivery is retried automatically and must be cancellable")
	}
	if !slices.Equal(cancellableQueueStatuses(QueueMonitorDelivery), []string{"queued", "sending", "failed"}) {
		t.Fatalf("cancel must use the same statuses as the capability check, got %v", cancellableQueueStatuses(QueueMonitorDelivery))
	}
}
