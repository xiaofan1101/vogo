package commerce

import (
	"context"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
)

func commerceTextContext(lang i18n.Lang) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
}

func TestDefaultOrderSubjectUsesTheCreatorLanguage(t *testing.T) {
	zh := normalizeCommerceSubject(commerceTextContext(i18n.ZhCN), " ", "甲公司", "专业版", 3)
	en := normalizeCommerceSubject(commerceTextContext(i18n.EnUS), "", "甲公司", "专业版", 3)
	custom := normalizeCommerceSubject(commerceTextContext(i18n.EnUS), " 自定义标题 ", "甲公司", "专业版", 3)
	if zh != "甲公司 - 专业版 x 3个月" || en != "甲公司 - 专业版 x 3 month(s)" || custom != "自定义标题" {
		t.Fatalf("订单标题 = %q / %q / %q", zh, en, custom)
	}
}

func TestOrderPaidRenewalRemarkUsesDefaultLanguageForCallbacks(t *testing.T) {
	ctx := commerceTextContext(i18n.EnUS)
	if got := orderPaidRenewalRemark(ctx, "ORD1", true); got != "Order paid: ORD1" {
		t.Fatalf("后台登记收款的备注 = %q", got)
	}
	// 支付回调的请求来自支付平台，不按它带的语言写。
	if got := orderPaidRenewalRemark(ctx, "ORD1", false); got != "订单支付: ORD1" {
		t.Fatalf("支付回调的备注 = %q", got)
	}
}

func TestRenewalRequestNoticeRendersPerViewerLanguage(t *testing.T) {
	text := renewalRequestedNotice("t1", "甲公司", model.TenantRenewalCreateOutput{Months: 3, OrderNo: "ORD1", AmountCents: 12345})
	stored := text.StoredParams().MustToJsonString()
	zh := i18n.Stored(commerceTextContext(i18n.ZhCN), text.ContentKey, stored)
	en := i18n.Stored(commerceTextContext(i18n.EnUS), text.ContentKey, stored)
	if zh != "租户「甲公司」（t1）申请续费 3 个月，订单号 ORD1，金额 123.45 元。请核实线下到账后在「租户管理 → 订阅订单」中登记收款凭证。" {
		t.Fatalf("中文正文 = %q", zh)
	}
	if title := i18n.Stored(commerceTextContext(i18n.EnUS), text.TitleKey, stored); title != "Tenant renewal request" {
		t.Fatalf("英文标题 = %q", title)
	}
	if en != "Tenant \"甲公司\" (t1) requested a 3-month renewal. Order number: ORD1. Amount: CNY 123.45. After verifying that the offline payment has arrived, register the receipt voucher for the order under Tenant Management → Subscription Orders." {
		t.Fatalf("英文正文 = %q", en)
	}
}
