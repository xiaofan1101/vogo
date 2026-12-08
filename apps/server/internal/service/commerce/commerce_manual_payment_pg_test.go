package commerce

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/model"
)

// 线下收款确认：凭证号必填；登记的凭证号、备注、确认人和确认时间写进支付流水并在流水列表中可见；
// 同一凭证号不能再登记到另一张订单，已支付订单不能重复登记，线下渠道也不接受回调。
func TestOfflinePaymentConfirmationRecordsVoucherPostgres(t *testing.T) {
	ctx, tenant, order := pendingOrderFixture(t)
	ctx = bizctx.WithValues(ctx, bizctx.Values{UserID: 7, Username: "finance"})
	voucher := "BANK-" + order

	if _, err := Commerce().OrderPay(ctx, &model.CommerceOrderPayInput{OrderId: order, VoucherNo: "   "}); err == nil {
		t.Fatal("a blank voucher must be rejected")
	}
	if orderStatus(t, order) != commerceOrderStatusPending {
		t.Fatal("a rejected confirmation must leave the order pending")
	}

	result, err := Commerce().OrderPay(ctx, &model.CommerceOrderPayInput{OrderId: order, VoucherNo: "  " + voucher + " ", Remark: " 对公转账 "})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != commerceOrderStatusPaid || orderStatus(t, order) != commerceOrderStatusPaid {
		t.Fatalf("the confirmed order must be paid, got %+v", result)
	}
	payMethod, err := g.DB().GetValue(ctx, "SELECT pay_method FROM public.tenant_order WHERE id=$1", order)
	if err != nil || payMethod.String() != offlinePaymentProviderCode {
		t.Fatalf("the order must record the offline channel, got %q err=%v", payMethod.String(), err)
	}
	list, err := Commerce().PaymentList(ctx, &model.CommercePaymentListInput{Page: 1, PageSize: 10, TenantId: tenant, OrderId: order})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("expected one payment record, got %d", len(list.Items))
	}
	item := list.Items[0]
	if item.Provider != offlinePaymentProviderCode || item.ProviderTradeNo != voucher || item.Remark != "对公转账" ||
		item.ConfirmedByName != "finance" || item.ConfirmedAt == "" || item.ConfirmedAt != item.PaidAt {
		t.Fatalf("the payment must show the voucher, remark, confirmer and confirmation time, got %+v", item)
	}

	if _, err = Commerce().OrderPay(ctx, &model.CommerceOrderPayInput{OrderId: order, VoucherNo: "BANK-other"}); err == nil || !strings.Contains(err.Error(), "重复确认") {
		t.Fatalf("a paid order must not take a second voucher, got %v", err)
	}

	packageID, err := g.DB().GetValue(ctx, "SELECT package_id FROM public.tenant_order WHERE id=$1", order)
	if err != nil {
		t.Fatal(err)
	}
	other := fmt.Sprintf("oq%d", time.Now().UnixNano())
	if _, err = g.DB().Exec(ctx, "INSERT INTO public.tenant_order (id,tenant_id,package_id,order_no,amount_cents,currency,months,status) VALUES ($1,$2,$3,$1,500,'CNY',1,1)", other, tenant, packageID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err = Commerce().OrderPay(ctx, &model.CommerceOrderPayInput{OrderId: other, VoucherNo: voucher}); err == nil || !strings.Contains(err.Error(), "凭证号已登记过") {
		t.Fatalf("a voucher must not confirm a second order, got %v", err)
	}
	if orderStatus(t, other) != commerceOrderStatusPending {
		t.Fatal("the second order must stay pending")
	}
	if _, err = Commerce().PaymentCallback(ctx, &model.CommercePaymentCallbackInput{
		Provider: offlinePaymentProviderCode, OrderId: other, ProviderTradeNo: "CB-" + other, AmountCents: 500,
		Timestamp: time.Now().UTC().Format(time.RFC3339), Nonce: "n", Signature: "s",
	}); err == nil || !strings.Contains(err.Error(), "线下收款") {
		t.Fatalf("the offline channel must not accept callbacks, got %v", err)
	}
	if orderStatus(t, other) != commerceOrderStatusPending {
		t.Fatal("a rejected callback must leave the order pending")
	}
}

// 线下收款的订单退款不调用任何第三方：退款记录就是线下退款的人工登记，提交后直接记为已退款。
func TestOfflinePaymentRefundIsRecordedWithoutProviderPostgres(t *testing.T) {
	ctx, tenant, order := pendingOrderFixture(t)
	if _, err := Commerce().OrderPay(ctx, &model.CommerceOrderPayInput{OrderId: order, VoucherNo: "BANK-" + order}); err != nil {
		t.Fatal(err)
	}
	refund, err := Commerce().RefundCreate(ctx, &model.CommerceRefundCreateInput{
		RequestId: fmt.Sprintf("offline%d", time.Now().UnixNano()), OrderId: order, AmountCents: 200, Reason: "线下退款，转账单号 RF-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if refund.Status != commerceRefundSuccess {
		t.Fatalf("an offline refund registration must be recorded as refunded, got %q", refund.Status)
	}
	row, err := g.DB().GetOne(ctx, "SELECT provider, provider_trade_no, refunded_at FROM public.tenant_refund WHERE tenant_id=$1 AND id=$2", tenant, refund.Id)
	if err != nil {
		t.Fatal(err)
	}
	if row["provider"].String() != offlinePaymentProviderCode || row["provider_trade_no"].String() != "BANK-"+order || row["refunded_at"].IsEmpty() {
		t.Fatalf("the refund must keep the offline channel and voucher snapshot, got %v", row.Map())
	}
}
