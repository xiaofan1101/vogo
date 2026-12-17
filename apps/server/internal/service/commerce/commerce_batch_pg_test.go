package commerce

import (
	"context"
	"net/http"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/model"
)

func TestOrderBatchCloseSeparatesResultsAndAuditsEachOrderPostgres(t *testing.T) {
	ctx, tenant, pkg, paid := commercePaidOrderFixture(t)
	_, other, otherPkg, _ := commercePaidOrderFixture(t)
	a, b := insertPendingOrder(t, tenant, pkg), insertPendingOrder(t, other, otherPkg)
	ctx, log := operlog.WithRecorder(ctx, 0)
	items, err := Commerce().OrderBatchClose(ctx, []string{a, paid, "missing", b, a})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{a: commerceOrderStatusClosed, b: commerceOrderStatusClosed, paid: commerceOrderStatusPaid, "missing": 0}
	if len(items) != len(want) || len(log.Changes()) != len(want) {
		t.Fatalf("items=%+v changes=%+v", items, log.Changes())
	}
	for i, item := range items {
		expected, ok := want[item.OrderId]
		if !ok || item.Status != expected || (item.Reason != "") != (expected == 0) || log.Changes()[i].Id != item.OrderId {
			t.Fatalf("result or audit mismatch: %+v", item)
		}
		if expected != 0 && orderStatus(t, item.OrderId) != expected {
			t.Fatalf("unexpected stored status for %s", item.OrderId)
		}
		delete(want, item.OrderId)
	}
	if countRows(t, "SELECT count(*) FROM public.tenant_renewal_record WHERE tenant_id=$1", tenant) != 0 {
		t.Fatal("must not fulfil an already paid order twice")
	}
	retry, err := Commerce().OrderBatchClose(ctx, []string{a})
	if err != nil || len(retry) != 1 || retry[0].Status != commerceOrderStatusClosed {
		t.Fatalf("retry got %+v, %v", retry, err)
	}
}

func TestOrderBatchCloseVerifiesRemotePaymentPostgres(t *testing.T) {
	ctx, _, id := pendingOrderFixture(t)
	cfg, calls := wechatCloseTestChannel(t, http.StatusBadRequest, http.StatusOK, `{"out_trade_no":"`+id+`","transaction_id":"wx-`+id+`","trade_state":"SUCCESS","amount":{"total":500}}`)
	items := Commerce().closeBatchOrders(ctx, []string{id}, []paymentProviderConfig{cfg})
	if len(*calls) != 2 || items[0].Status != commerceOrderStatusPaid || orderStatus(t, id) != commerceOrderStatusPaid {
		t.Fatalf("verified payment must be fulfilled: %+v", items)
	}
	ctx, _, id = pendingOrderFixture(t)
	cfg, _ = wechatCloseTestChannel(t, http.StatusServiceUnavailable, http.StatusOK, `{}`)
	items = Commerce().closeBatchOrders(ctx, []string{id}, []paymentProviderConfig{cfg})
	if items[0].Status != 0 || items[0].Reason == "" || orderStatus(t, id) != commerceOrderStatusPending {
		t.Fatalf("failed verification must not close the order: %+v", items)
	}
}

func TestOrderBatchCloseSkipsRemainingOrdersOnCancellationPostgres(t *testing.T) {
	ctx, _, id := pendingOrderFixture(t)
	ctx, log := operlog.WithRecorder(ctx, 0)
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	items := Commerce().closeBatchOrders(ctx, []string{id}, nil)
	if len(items) != 1 || items[0].Status != 0 || items[0].Reason == "" || len(log.Changes()) != 1 || orderStatus(t, id) != commerceOrderStatusPending {
		t.Fatalf("cancelled batch must report an unprocessed order and leave it pending: %+v", items)
	}
}

func TestContractBatchReviewIsAtomicPostgres(t *testing.T) {
	ctx, _, _, order := commercePaidOrderFixture(t)
	save := func(url string) string {
		t.Helper()
		result, err := Commerce().ContractSave(ctx, &model.CommerceContractSaveInput{OrderId: order, Name: "合同", AttachmentUrl: url, Remark: "原始备注"})
		if err != nil {
			t.Fatal(err)
		}
		return result.Id
	}
	const file = "https://files.example.com/contract.pdf"
	draft, rejected, empty := save(file), save(file), save("")
	for _, status := range []string{"reviewing", "rejected"} {
		if _, err := Commerce().ContractStatus(ctx, &model.CommerceContractStatusInput{Id: rejected, Status: status, Remark: "驳回原因"}); err != nil {
			t.Fatal(err)
		}
	}
	ctx, log := operlog.WithRecorder(ctx, 0)
	for id, key := range map[string]string{empty: "commerce.contract_attachment_required", "missing": "commerce.contract_not_found"} {
		if err := Commerce().ContractBatchReview(ctx, []string{draft, id}); commerceErrorKey(err) != key {
			t.Fatalf("want %s, got %v", key, err)
		}
	}
	if len(log.Changes()) != 0 || countRows(t, "SELECT count(*) FROM public.tenant_contract WHERE id=$1 AND status='draft'", draft) != 1 {
		t.Fatal("failed batch must leave other contracts unchanged")
	}
	if err := Commerce().ContractBatchReview(ctx, []string{draft, rejected, draft}); err != nil {
		t.Fatal(err)
	}
	if len(log.Changes()) != 2 || countRows(t, "SELECT count(*) FROM public.tenant_contract WHERE status='reviewing' AND ((id=$1 AND remark='原始备注') OR (id=$2 AND remark='驳回原因'))", draft, rejected) != 2 {
		t.Fatal("review must preserve remarks and record one change per contract")
	}
	other := save(file)
	if err := Commerce().ContractBatchReview(ctx, []string{draft, other}); commerceErrorKey(err) != "commerce.contract_transition_invalid" || countRows(t, "SELECT count(*) FROM public.tenant_contract WHERE id=$1 AND status='draft'", other) != 1 {
		t.Fatalf("stale selection should be rejected: %v", err)
	}
}

func TestCommerceBatchRequiresPlatformAndBoundedSelection(t *testing.T) {
	for _, tc := range []struct {
		tenant string
		ids    []string
		key    string
	}{
		{"customer", []string{"id"}, "tenancy.platform_only"},
		{"default", nil, "common.batch_ids_required"},
		{"default", make([]string, 101), "common.batch_limit"},
	} {
		ctx := withOperationLog(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tc.tenant, UserID: 1}))
		_, err := Commerce().OrderBatchClose(ctx, tc.ids)
		if commerceErrorKey(err) != tc.key {
			t.Fatalf("order guard: want %s got %v", tc.key, err)
		}
		if err = Commerce().ContractBatchReview(ctx, tc.ids); commerceErrorKey(err) != tc.key {
			t.Fatalf("contract guard: want %s got %v", tc.key, err)
		}
	}
}
