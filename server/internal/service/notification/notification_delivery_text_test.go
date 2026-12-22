package notification

import (
	"context"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
)

// 投递记录的原因存编码：每个编码都登记了，同一条记录按查看人的语言读出；没登记的值原样返回。
func TestDeliveryReasonsRenderInEachLanguage(t *testing.T) {
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	for _, key := range []string{
		deliveryReasonAddressMissing, deliveryReasonEmailInvalid, deliveryReasonPhoneInvalid, deliveryReasonNoticeWithdrawn,
		deliveryReasonSendingInterrupted, deliveryReasonTargetInactive, deliveryReasonChannelFailed, deliveryReasonUnconfirmed,
		deliveryReasonRecipientOptedOut,
	} {
		if !i18n.Has(key) {
			t.Errorf("delivery reason %q is not registered", key)
			continue
		}
		if deliveryErrorText(context.Background(), key, nil) == deliveryErrorText(english, key, nil) {
			t.Errorf("delivery reason %q renders the same text in both languages", key)
		}
	}
	if got := deliveryErrorText(context.Background(), deliveryReasonUnconfirmed, nil); got != "发送结果待确认，请勿重复发送" {
		t.Fatalf("zh reason = %q", got)
	}
	if got := deliveryErrorText(english, deliveryReasonUnconfirmed, nil); got != "The result is unconfirmed. Do not send it again." {
		t.Fatalf("en reason = %q", got)
	}
	if got := deliveryErrorText(english, "provider says no", nil); got != "provider says no" {
		t.Fatalf("unregistered text was changed: %q", got)
	}
}
