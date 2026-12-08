package jobcenter

import (
	"context"
	"testing"

	"vogo/internal/library/i18n"
	"vogo/internal/service/alertmail"
)

// 系统写进表的原因都存编码：每个编码都登记了，中英文读出各不相同。
func TestStoredReasonCodesAreRegistered(t *testing.T) {
	for _, key := range []string{
		executionTimeoutError, agentLeaseExpiredReason, coveredByLaterExecutionReason, discardLaterReason,
		queuedAttemptExpiredReason, untrustedExecutionCancelReason, attemptLogTruncatedNotice,
		alertReasonSendingInterrupted, alertReasonStaleCancelled, alertReasonCancelledByAdmin, alertReasonRuleDisabled,
		alertReasonRuleDeleted, alertReasonReceiverRemoved, alertReasonDeliveryFailed,
		alertInboxTitleKey, alertInboxContentKey, alertmail.BudgetExceededReason, alertmail.ReceiverInvalidReason,
	} {
		if !i18n.Has(key) {
			t.Errorf("stored reason %q is not registered", key)
			continue
		}
		if i18n.Text(i18n.ZhCN, key, nil) == i18n.Text(i18n.EnUS, key, nil) {
			t.Errorf("stored reason %q renders the same text in both languages", key)
		}
	}
}

// 执行、分片和尝试的 error_message 混存系统原因、Agent 上报的错误和管理员填写的取消原因：只有系统原因按语言渲染。
func TestExecutionErrorTextTranslatesOnlySystemReasons(t *testing.T) {
	zh, en := context.Background(), englishContext()
	if got := executionErrorText(zh, agentLeaseExpiredReason); got != "Agent 租约已过期" {
		t.Fatalf("zh reason = %q", got)
	}
	if got := executionErrorText(en, agentLeaseExpiredReason); got != "The agent lease expired." {
		t.Fatalf("en reason = %q", got)
	}
	for _, raw := range []string{"", "exit status 1", "人工停止"} {
		if got := executionErrorText(en, raw); got != raw {
			t.Fatalf("agent or operator text %q was changed to %q", raw, got)
		}
	}
}

// 日志截断提示存编码，上限数值读出时由常量算出；Agent 上报的输出原样返回。
func TestExecutionLogTruncationNoticeRendersInEachLanguage(t *testing.T) {
	zh, en := context.Background(), englishContext()
	if got := executionLogContent(zh, attemptLogSystemStream, attemptLogTruncatedSeq, attemptLogTruncatedNotice); got != "本次尝试的日志超过 10 MiB 上限，后续输出已丢弃" {
		t.Fatalf("zh notice = %q", got)
	}
	if got := executionLogContent(en, attemptLogSystemStream, attemptLogTruncatedSeq, attemptLogTruncatedNotice); got != "This attempt's log exceeded the 10 MiB limit. Later output was discarded." {
		t.Fatalf("en notice = %q", got)
	}
	if got := executionLogContent(en, "stdout", 1, attemptLogTruncatedNotice); got != attemptLogTruncatedNotice {
		t.Fatalf("agent output was rendered as a notice: %q", got)
	}
}
