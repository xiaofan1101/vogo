package commerce

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// commercePaidOrderFixture 建一个套餐和一张已支付订单，返回上下文、租户、套餐和订单 ID。
func commercePaidOrderFixture(t *testing.T) (context.Context, string, string, string) {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	ctx := withOperationLog(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1}))
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	pkg, order := "p"+suffix, "o"+suffix
	for _, query := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO public.tenant_package (id,name,code,status,monthly_price_cents) VALUES ($1,$1,$1,1,1000)", []any{pkg}},
		{"INSERT INTO public.tenant_order (id,tenant_id,package_id,order_no,amount_cents,currency,months,status,paid_at) VALUES ($1,$2,$3,$4,1000,'CNY',1,2,NOW())", []any{order, tenant, pkg, "O" + suffix}},
	} {
		if _, err := g.DB().Exec(ctx, query.sql, query.args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM public.tenant_invoice WHERE tenant_id=$1", "DELETE FROM public.tenant_contract WHERE tenant_id=$1",
			"DELETE FROM public.tenant_refund WHERE tenant_id=$1", "DELETE FROM public.tenant_payment WHERE tenant_id=$1",
			"DELETE FROM public.tenant_renewal_record WHERE tenant_id=$1",
			"DELETE FROM public.tenant_order WHERE tenant_id=$1",
		} {
			if _, err := g.DB().Exec(context.Background(), query, tenant); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_order WHERE package_id=$1", pkg)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", pkg)
	})
	return ctx, tenant, pkg, order
}

// 修复前给平台租户 default 下单不受限制，付款后平台租户被绑上套餐和到期时间，到期后整个平台控制面停用。
func TestOrdersCannotTargetThePlatformTenantPostgres(t *testing.T) {
	ctx, _, pkg, _ := commercePaidOrderFixture(t)
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_order WHERE tenant_id='default' AND package_id=$1", pkg)
	})
	if _, err := New().OrderCreate(ctx, &model.CommerceOrderCreateInput{TenantId: consts.DefaultTenantId, PackageId: pkg, Months: 1}); err == nil || !strings.Contains(err.Error(), "平台租户") {
		t.Fatalf("an order for the platform tenant must be rejected, got %v", err)
	}
}

// 修复前合同附件地址和电子发票地址只限长度，可以存 javascript: 链接，前端直接当链接打开。
func TestCommerceDocumentLinksMustBeWebAddressesPostgres(t *testing.T) {
	ctx, _, _, order := commercePaidOrderFixture(t)
	for _, address := range []string{"javascript:alert(document.domain)", "data:text/html,x", "//evil.example.com/x"} {
		if _, err := New().ContractCreate(ctx, &model.CommerceContractCreateInput{OrderId: order, Name: "合同", AttachmentUrl: address}); err == nil {
			t.Fatalf("contract link %q must be rejected", address)
		}
	}
	if _, err := New().ContractCreate(ctx, &model.CommerceContractCreateInput{OrderId: order, Name: "合同", AttachmentUrl: "https://files.example.com/contract.pdf"}); err != nil {
		t.Fatalf("an https contract link must be accepted: %v", err)
	}
	invoice, err := New().InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{OrderId: order, Title: "抬头"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = New().InvoiceStatus(ctx, &model.CommerceInvoiceStatusInput{Id: invoice.Id, Status: "issued", InvoiceNo: "INV-1", FileUrl: "javascript:alert(1)"}); err == nil {
		t.Fatal("an invoice file link with javascript: must be rejected")
	}
}

// 修复前一张订单可以开多张发票，全额退款后仍能开票；已开的发票再提交一次“已开票”，号码和附件会被改写。
func TestInvoicesAreCappedByTheOrderAndImmutableOnceIssuedPostgres(t *testing.T) {
	ctx, tenant, _, order := commercePaidOrderFixture(t)
	first, err := New().InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{OrderId: order, Title: "抬头"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = New().InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{OrderId: order, Title: "抬头"}); err == nil {
		t.Fatal("a second invoice for a fully invoiced order must be rejected")
	}
	if _, err = New().InvoiceStatus(ctx, &model.CommerceInvoiceStatusInput{Id: first.Id, Status: "issued", InvoiceNo: "INV-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err = New().InvoiceStatus(ctx, &model.CommerceInvoiceStatusInput{Id: first.Id, Status: "issued", InvoiceNo: "INV-2"}); err == nil {
		t.Fatal("an issued invoice must not be rewritten")
	}
	if _, err = New().InvoiceStatus(ctx, &model.CommerceInvoiceStatusInput{Id: first.Id, Status: "voided"}); err != nil {
		t.Fatal(err)
	}
	if _, err = g.DB().Exec(ctx, `INSERT INTO public.tenant_refund (id,tenant_id,order_id,amount_cents,status,refunded_at) VALUES ($1,$2,$3,1000,'success',NOW())`,
		fmt.Sprintf("r%d", time.Now().UnixNano()), tenant, order); err != nil {
		t.Fatal(err)
	}
	if _, err = New().InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{OrderId: order, Title: "抬头"}); err == nil {
		t.Fatal("a fully refunded order must not be invoiced")
	}
}

// 平台租户不能有订单：数据库约束兜底，任何入口写入平台租户的订单都会失败，付款回调也就不会遇到无法履约的平台订单。
func TestPlatformTenantOrdersAreRejectedByTheDatabasePostgres(t *testing.T) {
	ctx, _, pkg, _ := commercePaidOrderFixture(t)
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.tenant_order (id,tenant_id,package_id,order_no,amount_cents,currency,months,status) VALUES ($1,'default',$2,$1,100,'CNY',1,1)",
		fmt.Sprintf("od%d", time.Now().UnixNano()), pkg); err == nil {
		t.Fatal("the database must reject an order for the platform tenant")
	}
}

func pendingOrderFixture(t *testing.T) (context.Context, string, string) {
	t.Helper()
	ctx, tenant, pkg, _ := commercePaidOrderFixture(t)
	return ctx, tenant, insertPendingOrder(t, tenant, pkg)
}

// insertPendingOrder 给租户建一张 500 分、1 个月的待支付订单，返回订单 ID；由 commercePaidOrderFixture 的清理按租户删除。
func insertPendingOrder(t *testing.T, tenant, pkg string) string {
	t.Helper()
	order := fmt.Sprintf("op%d", snowflake.GenID())
	if _, err := g.DB().Exec(context.Background(), "INSERT INTO public.tenant_order (id,tenant_id,package_id,order_no,amount_cents,currency,months,status) VALUES ($1,$2,$3,$1,500,'CNY',1,1)", order, tenant, pkg); err != nil {
		t.Fatal(err)
	}
	return order
}

func orderStatus(t *testing.T, order string) int {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT status FROM public.tenant_order WHERE id=$1", order)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int()
}

// 关闭订单：渠道交易关闭后本地订单标为已关闭，之后的付款回调不会再找到可履约的待支付订单。
func TestClosingAnOrderClosesItAfterTheChannelPostgres(t *testing.T) {
	ctx, _, order := pendingOrderFixture(t)
	cfg, calls := wechatCloseTestChannel(t, http.StatusNoContent, http.StatusOK, `{"out_trade_no":"`+order+`","trade_state":"CLOSED","amount":{"total":500}}`)
	result, err := (New()).closeOrder(ctx, order, []paymentProviderConfig{cfg, {Code: "alipay"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != commerceOrderStatusClosed || orderStatus(t, order) != commerceOrderStatusClosed || len(*calls) != 2 {
		t.Fatalf("the order must be closed after the channel trade, got %+v status=%d calls=%v", result, orderStatus(t, order), *calls)
	}
}

// 渠道上已经付款：按付款确认履约，不关单，钱不会卡在渠道里。
func TestClosingAnOrderPaidAtTheChannelFulfilsItPostgres(t *testing.T) {
	ctx, _, order := pendingOrderFixture(t)
	cfg, _ := wechatCloseTestChannel(t, http.StatusBadRequest, http.StatusOK, `{"out_trade_no":"`+order+`","transaction_id":"wx-`+order+`","trade_state":"SUCCESS","amount":{"total":500}}`)
	result, err := (New()).closeOrder(ctx, order, []paymentProviderConfig{cfg})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != commerceOrderStatusPaid || orderStatus(t, order) != commerceOrderStatusPaid {
		t.Fatalf("an order paid at the channel must be fulfilled, got %+v", result)
	}
}

// 渠道暂时不可用：不关本地订单，避免客户随后付款却无法履约。
func TestClosingAnOrderKeepsItPendingWhenTheChannelFailsPostgres(t *testing.T) {
	ctx, _, order := pendingOrderFixture(t)
	cfg, _ := wechatCloseTestChannel(t, http.StatusServiceUnavailable, http.StatusOK, `{}`)
	_, err := (New()).closeOrder(ctx, order, []paymentProviderConfig{cfg})
	// 要让管理员看到关不掉的原因，不能变成「系统内部错误」。
	if message, _ := inputerror.Message(err); message.Key != "commerce.order_close_remote_failed" || !inputerror.IsClientError(err) {
		t.Fatalf("the order must stay pending while the channel trade cannot be closed, with a reason the operator can read, got %v", err)
	}
	if orderStatus(t, order) != commerceOrderStatusPending {
		t.Fatal("the local order must not be closed")
	}
}

// 关单和渠道确认之间，并发的付款回调已经把订单确认为已支付：本地关单只改仍待支付的订单，改不到时返回订单现在的
// 状态（已支付），不把已经履约的订单改成已关闭。这里让假渠道在返回查单结果前先把订单改成已支付，模拟回调先提交。
func TestClosingAnOrderPaidConcurrentlyReportsItAsPaidPostgres(t *testing.T) {
	ctx, _, order := pendingOrderFixture(t)
	cfg, _ := wechatCloseTestChannelWithQueryHook(t, http.StatusNoContent, http.StatusOK, `{"out_trade_no":"`+order+`","trade_state":"CLOSED","amount":{"total":500}}`, func() {
		if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant_order SET status=$1 WHERE id=$2", commerceOrderStatusPaid, order); err != nil {
			t.Error(err)
		}
	})
	result, err := (New()).closeOrder(ctx, order, []paymentProviderConfig{cfg})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != commerceOrderStatusPaid || orderStatus(t, order) != commerceOrderStatusPaid {
		t.Fatalf("an order paid while it was being closed must stay paid, got %+v status=%d", result, orderStatus(t, order))
	}
}

// withOperationLog 模拟经过操作日志中间件的请求：交给操作日志的变更有地方收。
func withOperationLog(ctx context.Context) context.Context {
	ctx, _ = operlog.WithRecorder(ctx, 0)
	return ctx
}
