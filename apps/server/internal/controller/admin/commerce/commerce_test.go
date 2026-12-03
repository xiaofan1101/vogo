package commerce

import (
	"os"
	"reflect"
	"strings"
	"testing"

	v1 "vogo/api/admin/commerce"
	"vogo/internal/model"
)

func TestOfficialPaymentCallbacksLogOriginalServerError(t *testing.T) {
	source, err := os.ReadFile("commerce.go")
	if err != nil {
		t.Fatalf("read commerce.go: %v", err)
	}
	content := string(source)
	for _, provider := range []string{"alipay", "wechatpay"} {
		if !strings.Contains(content, `logOfficialPaymentCallbackError(ctx, "`+provider+`", err)`) {
			t.Fatalf("%s callback must log the original server error before returning the provider failure response", provider)
		}
	}
}

func TestOrderListResponsePreservesAPIContract(t *testing.T) {
	item := model.CommerceOrderItem{
		Id: "1", OrderNo: "O1", TenantId: "tenant-a", TenantName: "Tenant A",
		PackageId: "package-a", PackageName: "Package A", Subject: "subject",
		AmountCents: 1200, Currency: "CNY", Months: 2, Status: 2,
		PayMethod: "offline", OrderType: "renewal", PaidAt: "paid", CreatedAt: "created",
	}
	got := orderListResponse(&model.CommerceOrderListOutput{Items: []model.CommerceOrderItem{item}, Total: 1})
	want := &v1.CommerceOrderListRes{Items: []v1.CommerceOrderItem{{
		Id: "1", OrderNo: "O1", TenantId: "tenant-a", TenantName: "Tenant A",
		PackageId: "package-a", PackageName: "Package A", Subject: "subject",
		AmountCents: 1200, Currency: "CNY", Months: 2, Status: 2,
		PayMethod: "offline", OrderType: "renewal", PaidAt: "paid", CreatedAt: "created",
	}}, Total: 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("orderListResponse() = %#v, want %#v", got, want)
	}
}

func TestPaymentListResponseExposesManualConfirmation(t *testing.T) {
	item := model.CommercePaymentItem{
		Id: "1", TenantId: "tenant-a", OrderId: "o1", OrderNo: "O1", Provider: "offline",
		ProviderTradeNo: "BANK-1", AmountCents: 1200, Status: "success", PaidAt: "paid", CreatedAt: "created",
		Remark: "对公转账", ConfirmedByName: "finance", ConfirmedAt: "confirmed",
	}
	got := paymentListResponse(&model.CommercePaymentListOutput{Items: []model.CommercePaymentItem{item}, Total: 1})
	want := &v1.CommercePaymentListRes{Items: []v1.CommercePaymentItem{{
		Id: "1", TenantId: "tenant-a", OrderId: "o1", OrderNo: "O1", Provider: "offline",
		ProviderTradeNo: "BANK-1", AmountCents: 1200, Status: "success", PaidAt: "paid", CreatedAt: "created",
		Remark: "对公转账", ConfirmedByName: "finance", ConfirmedAt: "confirmed",
	}}, Total: 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("paymentListResponse() = %#v, want %#v", got, want)
	}
}

func TestPaymentConfigResponsePreservesConfiguredFlags(t *testing.T) {
	got := paymentConfigResponse(&model.CommercePaymentConfigOutput{Items: []model.CommercePaymentProviderConfigItem{{
		Code: "alipay", Name: "Alipay", Enabled: true, ManualConfirm: true,
		AppId: "app", NotifyUrl: "notify", GatewayUrl: "gateway", BaseUrl: "base",
		MchId: "merchant", MerchantSerialNo: "serial", CallbackSecretConfigured: true,
		PrivateKeyConfigured: true, AlipayPublicKeyConfigured: true, AppAuthTokenConfigured: true,
		MerchantPrivateKeyConfigured: true, ApiV3KeyConfigured: true, PlatformPublicKeyConfigured: true,
	}}})
	if len(got.Items) != 1 {
		t.Fatalf("expected one payment config item, got %d", len(got.Items))
	}
	item := got.Items[0]
	if item.Code != "alipay" || item.AppId != "app" || !item.CallbackSecretConfigured ||
		!item.PrivateKeyConfigured || !item.AlipayPublicKeyConfigured || !item.AppAuthTokenConfigured ||
		!item.MerchantPrivateKeyConfigured || !item.ApiV3KeyConfigured || !item.PlatformPublicKeyConfigured {
		t.Fatalf("payment configuration fields were not preserved: %#v", item)
	}
}

func TestListResponsesKeepEmptyItemsNonNil(t *testing.T) {
	if got := subscriptionListResponse(&model.CommerceSubscriptionListOutput{}); got.Items == nil {
		t.Fatal("subscription items must be an empty array, not null")
	}
	if got := invoiceListResponse(&model.CommerceInvoiceListOutput{}); got.Items == nil {
		t.Fatal("invoice items must be an empty array, not null")
	}
	if got := contractListResponse(&model.CommerceContractListOutput{}); got.Items == nil {
		t.Fatal("contract items must be an empty array, not null")
	}
}
