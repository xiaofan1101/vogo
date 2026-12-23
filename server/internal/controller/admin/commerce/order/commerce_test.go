package order

import (
	"context"
	"reflect"
	"testing"

	orderv1 "vogo/api/admin/commerce/order/v1"
	"vogo/internal/model"
)

func TestOrderListResponsePreservesAPIContract(t *testing.T) {
	item := model.CommerceOrderItem{
		Id: "1", OrderNo: "O1", TenantId: "tenant-a", TenantName: "Tenant A",
		PackageId: "package-a", PackageName: "Package A", Subject: "subject",
		AmountCents: 1200, Currency: "CNY", Months: 2, Status: 2,
		PayMethod: "offline", OrderType: "renewal", PaidAt: "paid", CreatedAt: "created",
		CanInvoice: true, CanRefund: true,
	}
	got := OrderListResponse(context.Background(), &model.CommerceOrderListOutput{Items: []model.CommerceOrderItem{item}, Total: 1})
	want := &orderv1.GetListRes{Items: []orderv1.Item{{
		Id: "1", OrderNo: "O1", TenantId: "tenant-a", TenantName: "Tenant A",
		PackageId: "package-a", PackageName: "Package A", Subject: "subject",
		AmountCents: 1200, Currency: "CNY", Months: 2, Status: 2,
		PayMethod: "offline", PayMethodTypeName: "线下收款确认", OrderType: "renewal", PaidAt: "paid", CreatedAt: "created",
		CanInvoice: true, CanRefund: true,
	}}, Total: 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("OrderListResponse() = %#v, want %#v", got, want)
	}
}
