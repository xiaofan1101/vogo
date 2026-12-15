package commerce

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
)

func commerceRefundFixture(t *testing.T) (context.Context, model.CommerceRefundCreateInput) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires isolated PostgreSQL integration database")
	}
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	// 平台员工（default 租户）操作一个普通租户的订单；平台租户不能有订单（chk_tenant_order_not_platform）。
	tenant := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "default", UserID: 1})
	input := model.CommerceRefundCreateInput{RequestId: "r" + suffix, OrderId: "o" + suffix, AmountCents: 300, Reason: "退款回归"}
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Data(do.TenantPackage{Id: "p" + suffix, Name: "退款测试套餐", Code: "p" + suffix}).Insert(); err != nil {
			return err
		}
		if _, err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Data(do.TenantOrder{Id: input.OrderId, TenantId: tenant, PackageId: "p" + suffix, OrderNo: "O" + suffix, AmountCents: 500, Currency: "CNY", Status: commerceOrderStatusPaid}).Insert(); err != nil {
			return err
		}
		_, err := pgmodel.PublicTX(ctx, tx, dao.TenantPayment).Data(do.TenantPayment{Id: "t" + suffix, TenantId: tenant, OrderId: input.OrderId, Provider: "wechat_pay", ProviderTradeNo: "WX" + suffix, CallbackId: "WX" + suffix, AmountCents: 500, Status: "success"}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			for _, query := range []*gdb.Model{
				pgmodel.PublicTX(ctx, tx, dao.TenantRefund).Where(do.TenantRefund{TenantId: tenant, OrderId: input.OrderId}),
				pgmodel.PublicTX(ctx, tx, dao.TenantPayment).Where(do.TenantPayment{TenantId: tenant, OrderId: input.OrderId}),
				pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Where(do.TenantOrder{TenantId: tenant, Id: input.OrderId}),
				pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Where(do.TenantPackage{Id: "p" + suffix}),
			} {
				if _, err := query.Unscoped().Delete(); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("cleanup refund fixtures: %v", err)
		}
	})
	return ctx, input
}

func TestCommerceRefundStateAndTenantBindingPostgres(t *testing.T) {
	ctx, input := commerceRefundFixture(t)
	plan, err := prepareCommerceRefund(ctx, &input)
	if err != nil {
		t.Fatal(err)
	}
	remote := successfulRefundResult(plan.providerRequest())
	remote.ProviderRefundNo = "upstream-" + plan.Id
	remote.Status = commerceRefundProcessing
	if status, err := applyCommerceRefundResult(ctx, plan, remote); err != nil || status != commerceRefundProcessing {
		t.Fatalf("processing: %s, %v", status, err)
	}
	var row entity.TenantRefund
	read := func() {
		t.Helper()
		row = entity.TenantRefund{}
		if err := pgmodel.Public(ctx, dao.TenantRefund).Where(do.TenantRefund{TenantId: plan.TenantId, Id: plan.Id}).Scan(&row); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if row.RefundedAt != nil || row.Status != commerceRefundProcessing {
		t.Fatalf("processing must not finalize: %+v", row)
	}
	loaded, err := loadCommerceRefundPlan(ctx, nil, plan.TenantId, plan.Id)
	if err != nil || loaded.ProviderTradeNo != plan.ProviderTradeNo || loaded.CreatedAt.IsZero() {
		t.Fatalf("query snapshot: %+v, %v", loaded, err)
	}
	retry, err := prepareCommerceRefund(ctx, &input)
	if err != nil || retry.Id != plan.Id || retry.Status != commerceRefundProcessing {
		t.Fatalf("retry reset state: %+v, %v", retry, err)
	}
	wrongTenant := plan
	wrongTenant.TenantId = "unrelated-tenant"
	if _, err := applyCommerceRefundResult(ctx, wrongTenant, remote); err == nil {
		t.Fatal("cross-tenant result accepted")
	}
	wrongAmount := remote
	wrongAmount.AmountCents++
	if _, err := applyCommerceRefundResult(ctx, plan, wrongAmount); err == nil {
		t.Fatal("wrong amount accepted")
	}
	remote.Status = commerceRefundAbnormal
	if _, err := applyCommerceRefundResult(ctx, plan, remote); err != nil {
		t.Fatal(err)
	}
	other := input
	other.RequestId = "n" + input.RequestId[1:]
	if _, err := prepareCommerceRefund(ctx, &other); err == nil {
		t.Fatal("abnormal refund incorrectly released reserved amount")
	}
	remote.Status = commerceRefundSuccess
	if _, err := applyCommerceRefundResult(ctx, plan, remote); err != nil {
		t.Fatal(err)
	}
	read()
	if row.RefundedAt == nil {
		t.Fatal("successful refund lacks timestamp")
	}
	firstTimestamp := row.RefundedAt.TimestampNano()
	for _, status := range []string{commerceRefundSuccess, commerceRefundProcessing, commerceRefundAbnormal, commerceRefundClosed} {
		remote.Status = status
		remote.SuccessAt = remote.SuccessAt.Add(time.Hour)
		if actual, err := applyCommerceRefundResult(ctx, plan, remote); err != nil || actual != commerceRefundSuccess {
			t.Fatalf("terminal regression: %s, %v", actual, err)
		}
	}
	read()
	if row.RefundedAt.TimestampNano() != firstTimestamp {
		t.Fatal("duplicate or old result overwrote final timestamp")
	}
}

func TestCommerceRefundClosedAndConcurrentReservationPostgres(t *testing.T) {
	ctx, input := commerceRefundFixture(t)
	var wg sync.WaitGroup
	plans := make(chan commerceRefundPlan, 2)
	for index := 0; index < 2; index++ {
		candidate := input
		if index == 1 {
			candidate.RequestId = "n" + input.RequestId[1:]
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			plan, err := prepareCommerceRefund(ctx, &candidate)
			if err == nil {
				plans <- plan
			}
		}()
	}
	wg.Wait()
	close(plans)
	var accepted []commerceRefundPlan
	for plan := range plans {
		accepted = append(accepted, plan)
	}
	if len(accepted) != 1 {
		t.Fatalf("reserved beyond order amount, accepted %d", len(accepted))
	}
	plan := accepted[0]
	remote := successfulRefundResult(plan.providerRequest())
	remote.Status, remote.ProviderRefundNo = commerceRefundClosed, "upstream-"+plan.Id
	if _, err := applyCommerceRefundResult(ctx, plan, remote); err != nil {
		t.Fatal(err)
	}
	input.RequestId = "x" + input.RequestId[1:]
	if _, err := prepareCommerceRefund(ctx, &input); err != nil {
		t.Fatalf("closed refund should release reservation: %v", err)
	}
	input.RequestId = plan.Id
	retry, err := prepareCommerceRefund(ctx, &input)
	if err != nil || retry.Status != commerceRefundClosed {
		t.Fatalf("closed request reopened: %+v, %v", retry, err)
	}
}

func TestCommerceRefundQueryLeaseAndCallbackIdempotencyPostgres(t *testing.T) {
	ctx, input := commerceRefundFixture(t)
	plan, err := prepareCommerceRefund(ctx, &input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pgmodel.Public(ctx, dao.TenantRefund).Where(do.TenantRefund{TenantId: plan.TenantId, Id: plan.Id}).Data(do.TenantRefund{NextQueryAt: gtime.New(time.Now().Add(-time.Minute))}).Update(); err != nil {
		t.Fatal(err)
	}
	claimed, err := claimCommerceRefundQueries(ctx, 5)
	if err != nil || len(claimed) != 1 || claimed[0].Id != plan.Id {
		t.Fatalf("query claim: %+v, %v", claimed, err)
	}
	second, err := claimCommerceRefundQueries(ctx, 5)
	if err != nil || len(second) != 0 {
		t.Fatalf("duplicate active query lease: %+v, %v", second, err)
	}
	// A process crash leaves the lease in place; another worker can resume as
	// soon as it expires without resetting the business state or refund number.
	if _, err := pgmodel.Public(ctx, dao.TenantRefund).Where(do.TenantRefund{TenantId: plan.TenantId, Id: plan.Id}).Data(do.TenantRefund{NextQueryAt: gtime.New(time.Now().Add(-time.Minute))}).Update(); err != nil {
		t.Fatal(err)
	}
	recovered, err := claimCommerceRefundQueries(ctx, 5)
	if err != nil || len(recovered) != 1 || recovered[0].Id != plan.Id || recovered[0].Status != commerceRefundPending {
		t.Fatalf("expired lease recovery: %+v, %v", recovered, err)
	}
	remote := successfulRefundResult(plan.providerRequest())
	remote.ProviderRefundNo = "upstream-" + plan.Id
	if err := acceptWechatRefundNotification(ctx, remote); err != nil {
		t.Fatal(err)
	}
	if err := acceptWechatRefundNotification(ctx, remote); err != nil {
		t.Fatalf("duplicate callback: %v", err)
	}
	remote.OrderNo = "another-order"
	if err := acceptWechatRefundNotification(ctx, remote); err == nil {
		t.Fatal("callback accepted wrong order")
	}
}

// 退款对账 worker 领到到期的微信退款后去渠道查询；查询失败时只记下失败（last_error_code=provider_query_failed、查询时间），
// 把下次查询推后，退款状态不变，等下一轮再查。防的是查询失败后立刻反复重查，或者把一次失败当成退款结果写进去。
func TestCommerceRefundQueryFailureIsRecordedAndDeferredPostgres(t *testing.T) {
	ctx, input := commerceRefundFixture(t)
	plan, err := prepareCommerceRefund(ctx, &input)
	if err != nil {
		t.Fatal(err)
	}
	original := paymentProviderHTTPClient
	paymentProviderHTTPClient = &http.Client{Transport: refundTestTransport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("provider unreachable in tests")
	})}
	t.Cleanup(func() { paymentProviderHTTPClient = original })
	if _, err := pgmodel.Public(ctx, dao.TenantRefund).Where(do.TenantRefund{TenantId: plan.TenantId, Id: plan.Id}).Data(do.TenantRefund{NextQueryAt: gtime.New(time.Now().Add(-time.Minute))}).Update(); err != nil {
		t.Fatal(err)
	}
	checked, failed, err := reconcileCommerceRefunds(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	if checked < 1 || failed < 1 {
		t.Fatalf("reconciliation checked %d and failed %d refunds, want the due refund to be queried and fail", checked, failed)
	}
	var row entity.TenantRefund
	if err := pgmodel.Public(ctx, dao.TenantRefund).Where(do.TenantRefund{TenantId: plan.TenantId, Id: plan.Id}).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if row.Status != commerceRefundPending || row.LastErrorCode != "provider_query_failed" || row.LastQueryAt == nil || row.NextQueryAt == nil || !row.NextQueryAt.After(gtime.Now()) {
		t.Fatalf("a failed refund query = status %s error %q last query %v next query %v, want pending, recorded and deferred", row.Status, row.LastErrorCode, row.LastQueryAt, row.NextQueryAt)
	}
}
