package commerce

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 已关闭的订单不能再登记收款：付款只把待支付订单改成已支付。关单后登记凭证被拒绝，订单仍是已关闭，
// 不留支付流水和续费记录，租户的套餐和到期时间不变；凭证号也没有被占用，随后还能登记到另一张待支付订单。
func TestClosedOrderCannotBePaidPostgres(t *testing.T) {
	ctx, tenant, pkg, _ := commercePaidOrderFixture(t)
	closed, next := insertPendingOrder(t, tenant, pkg), insertPendingOrder(t, tenant, pkg)
	if _, err := New().OrderClose(ctx, &model.CommerceOrderCloseInput{OrderId: closed}); err != nil {
		t.Fatal(err)
	}
	if status := orderStatus(t, closed); status != commerceOrderStatusClosed {
		t.Fatalf("the order must be closed before paying, got status %d", status)
	}
	subscription := tenantSubscription(t, tenant)
	voucher := "BANK-" + closed

	if _, err := New().OrderPay(ctx, &model.CommerceOrderPayInput{OrderId: closed, VoucherNo: voucher}); err == nil {
		t.Fatal("a closed order must not be paid")
	}
	if status := orderStatus(t, closed); status != commerceOrderStatusClosed {
		t.Fatalf("a closed order must stay closed, got status %d", status)
	}
	if n := countRows(t, "SELECT count(*) FROM public.tenant_payment WHERE order_id=$1", closed); n != 0 {
		t.Fatalf("paying a closed order must not record a payment, got %d", n)
	}
	if n := countRows(t, "SELECT count(*) FROM public.tenant_renewal_record WHERE tenant_id=$1", tenant); n != 0 {
		t.Fatalf("paying a closed order must not renew the tenant, got %d renewal records", n)
	}
	if got := tenantSubscription(t, tenant); got != subscription {
		t.Fatalf("paying a closed order must not change the tenant's package or expiry: %q -> %q", subscription, got)
	}
	if _, err := New().OrderPay(ctx, &model.CommerceOrderPayInput{OrderId: next, VoucherNo: voucher}); err != nil {
		t.Fatalf("the rejected voucher must stay free for a pending order: %v", err)
	}
}

// 开票与退款预占靠订单行锁串行：退款预占锁住订单、还没提交时发起开票，开票必须等它提交，
// 再按「订单金额 - 有效发票 - 已退款和退款中」开票，开票金额加退款预占金额不超过订单金额。
// 用一个不提交的事务拿着退款预占，确定性地制造交错：没有行锁时开票读不到未提交的退款，会按订单全额开票。
func TestInvoiceWaitsForInFlightRefundReservationPostgres(t *testing.T) {
	ctx, tenant, _, order := commercePaidOrderFixture(t)
	insertSuccessfulPayment(t, tenant, order)
	refund := model.CommerceRefundCreateInput{RequestId: fmt.Sprintf("race%d", snowflake.GenID()), OrderId: order, AmountCents: 300, Reason: "开票并发"}

	invoiceErr, err := pgtest.ContendWithHeldLocks(ctx, func(txCtx context.Context, tx gdb.TX) error {
		_, err := prepareCommerceRefund(txCtx, &refund)
		return err
	}, func() error {
		_, err := New().InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{OrderId: order, Title: "抬头"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if invoiceErr != nil {
		t.Fatal(invoiceErr)
	}
	amount, invoiced, reserved := orderInvoicedAndRefundedCents(t, order)
	if reserved != refund.AmountCents || invoiced+reserved > amount {
		t.Fatalf("invoiced %d + reserved refunds %d must not exceed the order amount %d", invoiced, reserved, amount)
	}
}

// 订单列表标出还能不能开票、退款，规则与提交时一致：修复前全额退款或已全额开票的订单仍显示「申请发票」，点了才被拒绝。
// 已开票但没退款的订单仍可点退款：提交时会提示先驳回或作废发票。
func TestOrderListMarksWhatCanStillBeInvoicedOrRefundedPostgres(t *testing.T) {
	ctx, tenant, pkg, order := commercePaidOrderFixture(t)
	assertActions := func(step, id string, canInvoice, canRefund bool) {
		t.Helper()
		list, err := New().OrderList(ctx, &model.CommerceOrderListInput{Page: 1, PageSize: 20, TenantId: tenant})
		if err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(list.Items, func(item model.CommerceOrderItem) bool { return item.Id == id })
		if index < 0 {
			t.Fatalf("%s: order %s is missing from the list", step, id)
		}
		if item := list.Items[index]; item.CanInvoice != canInvoice || item.CanRefund != canRefund {
			t.Fatalf("%s: canInvoice=%t canRefund=%t, want %t and %t", step, item.CanInvoice, item.CanRefund, canInvoice, canRefund)
		}
	}
	addRefund := func(cents int64, status string) {
		t.Helper()
		if _, err := g.DB().Exec(ctx, "INSERT INTO public.tenant_refund (id,tenant_id,order_id,amount_cents,status) VALUES ($1,$2,$3,$4,$5)",
			fmt.Sprintf("r%d", snowflake.GenID()), tenant, order, cents, status); err != nil {
			t.Fatal(err)
		}
	}

	assertActions("unpaid order", insertPendingOrder(t, tenant, pkg), false, false)
	assertActions("paid order", order, true, true)

	invoice, err := New().InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{OrderId: order, Title: "抬头"})
	if err != nil {
		t.Fatal(err)
	}
	assertActions("fully invoiced order", order, false, true)

	if _, err = New().InvoiceStatus(ctx, &model.CommerceInvoiceStatusInput{Id: invoice.Id, Status: commerceInvoiceStatusRejected}); err != nil {
		t.Fatal(err)
	}
	assertActions("order whose invoice was rejected", order, true, true)

	addRefund(1000, commerceRefundClosed)
	assertActions("order whose refund was closed", order, true, true)
	addRefund(400, commerceRefundSuccess)
	assertActions("partly refunded order", order, true, true)
	addRefund(600, commerceRefundProcessing)
	assertActions("fully refunded order", order, false, false)
}

// tenantSubscription 返回租户当前的套餐和到期时间，用来比较付款前后是否变化。
func tenantSubscription(t *testing.T, tenant string) string {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT COALESCE(package_id,'') || '|' || COALESCE(expire_at::text,'') FROM public.tenant WHERE id=$1", tenant)
	if err != nil {
		t.Fatal(err)
	}
	return value.String()
}

func countRows(t *testing.T, query string, args ...any) int {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int()
}

// insertSuccessfulPayment 给订单补一条全额成功的线下收款流水，退款预占要用它确定退款渠道。
func insertSuccessfulPayment(t *testing.T, tenant, order string) {
	t.Helper()
	payment := fmt.Sprintf("pay%d", snowflake.GenID())
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO public.tenant_payment (id,tenant_id,order_id,provider,provider_trade_no,callback_id,amount_cents,status,paid_at)
		SELECT $1, tenant_id, id, $2, $1, $1, amount_cents, 'success', NOW() FROM public.tenant_order WHERE id=$3 AND tenant_id=$4`,
		payment, offlinePaymentProviderCode, order, tenant); err != nil {
		t.Fatal(err)
	}
}

// orderInvoicedAndRefundedCents 返回订单金额、订单上全部发票金额之和、全部退款金额之和。
func orderInvoicedAndRefundedCents(t *testing.T, order string) (amount, invoiced, refunded int64) {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), `SELECT o.amount_cents,
		(SELECT COALESCE(SUM(amount_cents),0) FROM public.tenant_invoice WHERE order_id=o.id) AS invoiced,
		(SELECT COALESCE(SUM(amount_cents),0) FROM public.tenant_refund WHERE order_id=o.id) AS refunded
		FROM public.tenant_order o WHERE o.id=$1`, order)
	if err != nil {
		t.Fatal(err)
	}
	return row["amount_cents"].Int64(), row["invoiced"].Int64(), row["refunded"].Int64()
}

// 退款也扣掉有效发票（已申请、已开具）：订单全额开票后再退款被拒，提示先驳回或作废发票；作废发票后可以退款，
// 重新开票只能开剩下的金额。开票加退款始终不超过订单金额。
func TestRefundCannotExceedTheUninvoicedAmountPostgres(t *testing.T) {
	ctx, tenant, _, order := commercePaidOrderFixture(t)
	insertSuccessfulPayment(t, tenant, order)
	invoice, err := New().InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{OrderId: order, Title: "抬头"})
	if err != nil {
		t.Fatal(err)
	}
	refund := model.CommerceRefundCreateInput{RequestId: fmt.Sprintf("inv%d", snowflake.GenID()), OrderId: order, AmountCents: 300, Reason: "已开票退款"}
	if _, err := prepareCommerceRefund(ctx, &refund); commerceErrorKey(err) != "commerce.refund_exceeds_uninvoiced" {
		t.Fatalf("refunding a fully invoiced order got %v, want commerce.refund_exceeds_uninvoiced", err)
	}
	if n := countRows(t, "SELECT count(*) FROM public.tenant_refund WHERE order_id=$1", order); n != 0 {
		t.Fatalf("a rejected refund must not be reserved, got %d refunds", n)
	}

	for _, status := range []model.CommerceInvoiceStatusInput{{Id: invoice.Id, Status: "issued", InvoiceNo: "INV-" + order}, {Id: invoice.Id, Status: "voided"}} {
		if _, err := New().InvoiceStatus(ctx, &status); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := prepareCommerceRefund(ctx, &refund); err != nil {
		t.Fatalf("after the invoice is voided the refund must be reserved: %v", err)
	}
	reissued, err := New().InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{OrderId: order, Title: "抬头"})
	if err != nil {
		t.Fatal(err)
	}
	if amount := countRows(t, "SELECT amount_cents FROM public.tenant_invoice WHERE id=$1", reissued.Id); amount != 700 {
		t.Fatalf("the reissued invoice must cover the remaining 700, got %d", amount)
	}
}

// 退款按原支付渠道原路退回：已支付订单没有成功的收款流水时不知道退到哪个渠道，退款申请被拒绝（提示缺少支付记录），
// 也不预占退款金额。防的是退款记录带着空渠道写进去，之后查询和回调都对不上任何渠道。
func TestRefundRequiresASuccessfulPaymentRecordPostgres(t *testing.T) {
	ctx, _, _, order := commercePaidOrderFixture(t)
	refund := model.CommerceRefundCreateInput{RequestId: fmt.Sprintf("nopay%d", snowflake.GenID()), OrderId: order, AmountCents: 300, Reason: "没有收款流水"}

	if _, err := prepareCommerceRefund(ctx, &refund); commerceErrorKey(err) != "commerce.refund_payment_missing" {
		t.Errorf("refunding a paid order without a payment record got %v, want commerce.refund_payment_missing", err)
	}
	if n := countRows(t, "SELECT count(*) FROM public.tenant_refund WHERE order_id=$1", order); n != 0 {
		t.Errorf("a refund without a payment record must not be reserved, got %d refunds", n)
	}
}

func commerceErrorKey(err error) string {
	message, _ := inputerror.Message(err)
	return message.Key
}
