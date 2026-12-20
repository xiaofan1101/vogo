package payment

import (
	"context"
	"reflect"
	"testing"

	paymentv1 "vogo/api/admin/commerce/payment/v1"
	"vogo/internal/model"
)

func TestPaymentListResponseExposesManualConfirmation(t *testing.T) {
	item := model.CommercePaymentItem{
		Id: "1", TenantId: "tenant-a", OrderId: "o1", OrderNo: "O1", Provider: "offline",
		ProviderTradeNo: "BANK-1", AmountCents: 1200, Status: "success", PaidAt: "paid", CreatedAt: "created",
		Remark: "对公转账", ConfirmedByName: "finance", ConfirmedAt: "confirmed",
	}
	got := PaymentListResponse(context.Background(), &model.CommercePaymentListOutput{Items: []model.CommercePaymentItem{item}, Total: 1})
	want := &paymentv1.GetListRes{Items: []paymentv1.Item{{
		Id: "1", TenantId: "tenant-a", OrderId: "o1", OrderNo: "O1", Provider: "offline", ProviderTypeName: "线下收款确认",
		ProviderTradeNo: "BANK-1", AmountCents: 1200, Status: "success", PaidAt: "paid", CreatedAt: "created",
		Remark: "对公转账", ConfirmedByName: "finance", ConfirmedAt: "confirmed",
	}}, Total: 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("PaymentListResponse() = %#v, want %#v", got, want)
	}
}
