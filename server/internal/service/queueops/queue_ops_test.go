package queueops

import (
	"context"
	"slices"
	"strings"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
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

func TestQueueErrorTextRemovesCredentialsAndURLQuery(t *testing.T) {
	got := queueErrorText(context.Background(), "request https://user:secret@example.com/hook?token=secret#fragment failed with token=abc", "")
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

// 队列项的错误存编码和参数：同一条记录按查看人的语言分别读出中文、英文；没登记的原文原样显示。
func TestQueueErrorTextRendersStoredKeysForTheViewer(t *testing.T) {
	zh := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.ZhCN)})
	en := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	for _, item := range []struct{ key, params, zh, en string }{
		{queueDeliveryCancelledKey, "{}", "已由管理员取消", "Cancelled by an administrator."},
		{queueAttachmentWithdrawnKey, "{}", "已由管理员撤回永久删除，文件保留在回收站",
			"An administrator withdrew the permanent deletion. The file remains in the recycle bin."},
		{"common.text", `{"text":"smtp: 550 mailbox unavailable"}`, "smtp: 550 mailbox unavailable", "smtp: 550 mailbox unavailable"},
		{"第三方原文", "", "第三方原文", "第三方原文"},
	} {
		if got := queueErrorText(zh, item.key, item.params); got != item.zh {
			t.Errorf("zh %s = %q, want %q", item.key, got, item.zh)
		}
		if got := queueErrorText(en, item.key, item.params); got != item.en {
			t.Errorf("en %s = %q, want %q", item.key, got, item.en)
		}
	}
}
