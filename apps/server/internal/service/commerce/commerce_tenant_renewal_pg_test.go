package commerce

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

const renewalTestMonthlyPrice = 1234

// renewalTenantFixture 建一个有套餐、3 天后到期的普通租户，返回该租户管理员的上下文、租户 ID、套餐 ID 和原到期时间。
func renewalTenantFixture(t *testing.T) (context.Context, string, string, time.Time) {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	pkg := fmt.Sprintf("rp%d", utility.GenID())
	expireAt := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Second)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.tenant_package (id,name,code,status,monthly_price_cents) VALUES ($1,$1,$1,1,$2)", pkg, renewalTestMonthlyPrice); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET package_id=$1, expire_at=$2 WHERE id=$3", pkg, expireAt, tenant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for _, query := range []string{
			"DELETE FROM public.tenant_payment WHERE tenant_id=$1", "DELETE FROM public.tenant_renewal_record WHERE tenant_id=$1",
			"DELETE FROM public.tenant_subscription WHERE tenant_id=$1", "DELETE FROM public.tenant_order WHERE tenant_id=$1",
			"UPDATE public.tenant SET package_id=NULL WHERE id=$1",
		} {
			if _, err := g.DB().Exec(ctx, query, tenant); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant_package WHERE id=$1", pkg); err != nil {
			t.Errorf("cleanup package: %v", err)
		}
		cleanupRenewalNotices(t, tenant)
	})
	return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: utility.GenID(), Username: "tenant-admin"}), tenant, pkg, expireAt
}

// cleanupRenewalNotices 删除续费申请发给平台管理员的站内信（平台租户下，受 RLS 约束，在平台租户上下文里删）。
func cleanupRenewalNotices(t *testing.T, tenant string) {
	t.Helper()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId})
	err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM admin_notice_recipient WHERE tenant_id='default' AND notice_id IN (
			SELECT id FROM admin_notice WHERE tenant_id='default' AND source_key LIKE 'tenant-renewal-order:%' AND content LIKE $1)`, "%（"+tenant+"）%"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM admin_notice WHERE tenant_id='default' AND source_key LIKE 'tenant-renewal-order:%' AND content LIKE $1", "%（"+tenant+"）%")
		return err
	})
	if err != nil {
		t.Errorf("cleanup renewal notices: %v", err)
	}
}

type renewalOrderRow struct {
	TenantId    string `json:"tenant_id"`
	PackageId   string `json:"package_id"`
	AmountCents int64  `json:"amount_cents"`
	Months      int    `json:"months"`
	Status      int    `json:"status"`
	PayMethod   string `json:"pay_method"`
	OrderType   string `json:"order_type"`
	CreatedBy   int64  `json:"created_by"`
}

func renewalOrder(t *testing.T, orderId string) renewalOrderRow {
	t.Helper()
	var row renewalOrderRow
	if err := g.DB().GetScan(context.Background(), &row, "SELECT tenant_id, package_id, amount_cents, months, status, pay_method, order_type, created_by FROM public.tenant_order WHERE id=$1", orderId); err != nil {
		t.Fatal(err)
	}
	return row
}

// 金额由服务端按套餐单月价格乘月数计算；续费申请是线下收款的待支付订单，订单类型为 renewal；不在可选范围内的时长被拒绝。
func TestTenantRenewalAmountIsComputedByServerPostgres(t *testing.T) {
	ctx, tenant, pkg, _ := renewalTenantFixture(t)
	if _, err := Commerce().TenantRenewalCreate(ctx, 2); err == nil {
		t.Fatal("a duration outside the offered options must be rejected")
	}
	result, err := Commerce().TenantRenewalCreate(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	if result.AmountCents != 3*renewalTestMonthlyPrice || result.Months != 3 {
		t.Fatalf("the amount must be monthly price x months, got %+v", result)
	}
	row := renewalOrder(t, result.OrderId)
	want := renewalOrderRow{TenantId: tenant, PackageId: pkg, AmountCents: 3 * renewalTestMonthlyPrice, Months: 3,
		Status: consts.TenantOrderStatusPending, PayMethod: offlinePaymentProviderCode, OrderType: consts.TenantOrderTypeRenewal, CreatedBy: bizctx.UserID(ctx)}
	if row != want {
		t.Fatalf("renewal order = %+v, want %+v", row, want)
	}
	options := RenewalOptions(renewalTestMonthlyPrice)
	if len(options) != 4 || options[3].Months != 12 || options[3].AmountCents != 12*renewalTestMonthlyPrice {
		t.Fatalf("renewal options must be priced by the server, got %+v", options)
	}
}

// 同一租户同时只能有一笔待支付的续费申请：再次申请得到明确提示；绕过检查直接写库也被唯一索引挡住；取消后可以重新申请。
func TestTenantRenewalAllowsOnlyOnePendingRequestPostgres(t *testing.T) {
	ctx, tenant, pkg, _ := renewalTenantFixture(t)
	first, err := Commerce().TenantRenewalCreate(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Commerce().TenantRenewalCreate(ctx, 6); err == nil || !strings.Contains(err.Error(), "已有一笔待支付的续费申请") || !strings.Contains(err.Error(), first.OrderNo) {
		t.Fatalf("a second pending renewal must be rejected with the pending order number, got %v", err)
	}
	_, err = g.DB().Exec(context.Background(), "INSERT INTO public.tenant_order (id,tenant_id,package_id,order_no,amount_cents,currency,months,status,order_type) VALUES ($1,$2,$3,$1,100,'CNY',1,1,'renewal')", fmt.Sprintf("rd%d", utility.GenID()), tenant, pkg)
	if !isPendingRenewalConflict(err) {
		t.Fatalf("the unique index must reject a concurrent second pending renewal, got %v", err)
	}
	pending, err := Commerce().TenantPendingRenewal(ctx, tenant)
	if err != nil || pending == nil || pending.OrderId != first.OrderId {
		t.Fatalf("the pending renewal must be the first request, got %+v err=%v", pending, err)
	}
	cancelled, err := Commerce().TenantRenewalCancel(ctx, first.OrderId)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != consts.TenantOrderStatusClosed || orderStatus(t, first.OrderId) != consts.TenantOrderStatusClosed {
		t.Fatalf("the cancelled renewal must be closed, got %+v", cancelled)
	}
	if _, err := Commerce().TenantRenewalCancel(ctx, first.OrderId); err == nil {
		t.Fatal("a closed renewal cannot be cancelled again")
	}
	if _, err := Commerce().TenantRenewalCreate(ctx, 1); err != nil {
		t.Fatalf("a new renewal must be allowed after cancelling, got %v", err)
	}
}

// 租户隔离：B 看不到 A 的订单，也不能取消 A 的续费申请；租户也不能借取消接口关闭平台建的订单。
func TestTenantRenewalOrdersAreIsolatedPostgres(t *testing.T) {
	ctxA, tenantA, pkgA, _ := renewalTenantFixture(t)
	ctxB, tenantB, _, _ := renewalTenantFixture(t)
	orderA, err := Commerce().TenantRenewalCreate(ctxA, 1)
	if err != nil {
		t.Fatal(err)
	}
	platformOrder := fmt.Sprintf("rpo%d", utility.GenID())
	if _, err := g.DB().Exec(context.Background(), "INSERT INTO public.tenant_order (id,tenant_id,package_id,order_no,amount_cents,currency,months,status) VALUES ($1,$2,$3,$1,500,'CNY',1,1)", platformOrder, tenantA, pkgA); err != nil {
		t.Fatal(err)
	}

	listB, err := Commerce().TenantOrderList(ctxB, &model.TenantOwnOrderListInput{Page: 1, PageSize: 100})
	if err != nil {
		t.Fatal(err)
	}
	if listB.Total != 0 || len(listB.Items) != 0 {
		t.Fatalf("tenant %s must not see other tenants' orders, got %+v", tenantB, listB.Items)
	}
	listA, err := Commerce().TenantOrderList(ctxA, &model.TenantOwnOrderListInput{Page: 1, PageSize: 100})
	if err != nil {
		t.Fatal(err)
	}
	if listA.Total != 2 {
		t.Fatalf("tenant A must see its own two orders, got %d", listA.Total)
	}
	for _, item := range listA.Items {
		if item.TenantId != tenantA {
			t.Fatalf("tenant A listed another tenant's order %+v", item)
		}
	}
	// 平台订单列表同样能查询（修复前关联租户表、套餐表后软删除条件列名歧义），并能区分订单类型。
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1})
	platformList, err := Commerce().OrderList(platformCtx, &model.CommerceOrderListInput{Page: 1, PageSize: 100, TenantId: tenantA})
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]string{}
	for _, item := range platformList.Items {
		types[item.Id] = item.OrderType
	}
	if types[orderA.OrderId] != consts.TenantOrderTypeRenewal || types[platformOrder] != consts.TenantOrderTypePlatform {
		t.Fatalf("the platform order list must show order types, got %v", types)
	}

	if _, err := Commerce().TenantRenewalCancel(ctxB, orderA.OrderId); err == nil || !strings.Contains(err.Error(), "续费订单不存在") {
		t.Fatalf("tenant B must not cancel tenant A's renewal, got %v", err)
	}
	if orderStatus(t, orderA.OrderId) != consts.TenantOrderStatusPending {
		t.Fatal("tenant A's renewal must stay pending")
	}
	if _, err := Commerce().TenantRenewalCancel(ctxA, platformOrder); err == nil || !strings.Contains(err.Error(), "续费订单不存在") {
		t.Fatalf("a tenant must not close a platform-created order, got %v", err)
	}
	if orderStatus(t, platformOrder) != consts.TenantOrderStatusPending {
		t.Fatal("the platform order must stay pending")
	}
}

// 平台租户没有套餐：查看订单、申请续费、取消续费都明确拒绝。
func TestTenantRenewalRejectsThePlatformTenantPostgres(t *testing.T) {
	pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1})
	if _, err := Commerce().TenantOrderList(ctx, &model.TenantOwnOrderListInput{Page: 1, PageSize: 10}); err == nil || !strings.Contains(err.Error(), "平台租户") {
		t.Fatalf("the platform tenant must be rejected from the tenant order list, got %v", err)
	}
	if _, err := Commerce().TenantRenewalCreate(ctx, 1); err == nil || !strings.Contains(err.Error(), "平台租户") {
		t.Fatalf("the platform tenant must not request a renewal, got %v", err)
	}
	if _, err := Commerce().TenantRenewalCancel(ctx, "any"); err == nil || !strings.Contains(err.Error(), "平台租户") {
		t.Fatalf("the platform tenant must not cancel a renewal, got %v", err)
	}
}

// 平台确认收款后走现有流程：订单已支付，租户到期时间在原到期时间上延长申请的月数；平台管理员收到续费申请站内信。
func TestTenantRenewalPaymentExtendsExpiryPostgres(t *testing.T) {
	ctx, tenant, _, oldExpireAt := renewalTenantFixture(t)
	order, err := Commerce().TenantRenewalCreate(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	notices, err := countPlatformRenewalNotices(order.OrderId)
	if err != nil {
		t.Fatal(err)
	}
	if notices == 0 {
		t.Fatal("platform administrators must receive an inbox notice for the renewal request")
	}

	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1, Username: "finance"})
	result, err := Commerce().OrderPay(platformCtx, &model.CommerceOrderPayInput{OrderId: order.OrderId, VoucherNo: "BANK-" + order.OrderId})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != consts.TenantOrderStatusPaid {
		t.Fatalf("the renewal must be paid, got %+v", result)
	}
	expireAt, err := g.DB().GetValue(context.Background(), "SELECT expire_at FROM public.tenant WHERE id=$1", tenant)
	if err != nil {
		t.Fatal(err)
	}
	if want := oldExpireAt.AddDate(0, 3, 0); !expireAt.Time().UTC().Equal(want) {
		t.Fatalf("expiry must be extended by 3 months from %s to %s, got %s", oldExpireAt, want, expireAt.Time().UTC())
	}
	pending, err := Commerce().TenantPendingRenewal(ctx, tenant)
	if err != nil || pending != nil {
		t.Fatalf("a paid renewal must no longer be pending, got %+v err=%v", pending, err)
	}
	if _, err := Commerce().TenantRenewalCancel(ctx, order.OrderId); err == nil {
		t.Fatal("a paid renewal cannot be cancelled")
	}
}

func countPlatformRenewalNotices(orderId string) (int, error) {
	count := 0
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId})
	err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.GetValue("SELECT COUNT(*) FROM admin_notice WHERE tenant_id='default' AND source_key LIKE $1", "tenant-renewal-order:"+orderId+":%")
		count = value.Int()
		return err
	})
	return count, err
}
