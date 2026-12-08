package commerce

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	v1 "vogo/api/admin/commerce"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
)

func englishContext() context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
}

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
	got := orderListResponse(context.Background(), &model.CommerceOrderListOutput{Items: []model.CommerceOrderItem{item}, Total: 1})
	want := &v1.CommerceOrderListRes{Items: []v1.CommerceOrderItem{{
		Id: "1", OrderNo: "O1", TenantId: "tenant-a", TenantName: "Tenant A",
		PackageId: "package-a", PackageName: "Package A", Subject: "subject",
		AmountCents: 1200, Currency: "CNY", Months: 2, Status: 2,
		PayMethod: "offline", PayMethodTypeName: "线下收款确认", OrderType: "renewal", PaidAt: "paid", CreatedAt: "created",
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
	got := paymentListResponse(context.Background(), &model.CommercePaymentListOutput{Items: []model.CommercePaymentItem{item}, Total: 1})
	want := &v1.CommercePaymentListRes{Items: []v1.CommercePaymentItem{{
		Id: "1", TenantId: "tenant-a", OrderId: "o1", OrderNo: "O1", Provider: "offline", ProviderTypeName: "线下收款确认",
		ProviderTradeNo: "BANK-1", AmountCents: 1200, Status: "success", PaidAt: "paid", CreatedAt: "created",
		Remark: "对公转账", ConfirmedByName: "finance", ConfirmedAt: "confirmed",
	}}, Total: 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("paymentListResponse() = %#v, want %#v", got, want)
	}
}

func TestPaymentConfigResponsePreservesConfiguredFlags(t *testing.T) {
	got := paymentConfigResponse(context.Background(), &model.CommercePaymentConfigOutput{Items: []model.CommercePaymentProviderConfigItem{{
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

// 渠道类型名是后端定义的名称，按请求语言翻译；「渠道名称」是平台填写的数据，原样返回；不认识的渠道显示编码，未支付的订单为空。
func TestPaymentProviderTypeNamesFollowRequestLanguage(t *testing.T) {
	ctx := englishContext()
	configs := paymentConfigResponse(ctx, &model.CommercePaymentConfigOutput{Items: []model.CommercePaymentProviderConfigItem{
		{Code: "alipay", Name: "支付宝"}, {Code: "offline", Name: "对公转账"},
	}})
	if got := []string{configs.Items[0].TypeName, configs.Items[1].TypeName}; !reflect.DeepEqual(got, []string{"Alipay", "Offline payment"}) {
		t.Fatalf("config type names = %v", got)
	}
	if configs.Items[1].Name != "对公转账" {
		t.Fatalf("channel name must be returned as entered, got %q", configs.Items[1].Name)
	}
	payments := paymentListResponse(ctx, &model.CommercePaymentListOutput{Items: []model.CommercePaymentItem{{Provider: "wechat_pay"}, {Provider: "legacy"}}})
	if got := []string{payments.Items[0].ProviderTypeName, payments.Items[1].ProviderTypeName}; !reflect.DeepEqual(got, []string{"WeChat Pay", "legacy"}) {
		t.Fatalf("payment type names = %v", got)
	}
	refunds := refundListResponse(ctx, &model.CommerceRefundListOutput{Items: []model.CommerceRefundItem{{Provider: "generic_hmac"}}})
	if refunds.Items[0].ProviderTypeName != "Generic HMAC payment" {
		t.Fatalf("refund type name = %q", refunds.Items[0].ProviderTypeName)
	}
	orders := orderListResponse(ctx, &model.CommerceOrderListOutput{Items: []model.CommerceOrderItem{{PayMethod: ""}}})
	if orders.Items[0].PayMethodTypeName != "" {
		t.Fatalf("an unpaid order has no channel type name, got %q", orders.Items[0].PayMethodTypeName)
	}
}

func TestListResponsesKeepEmptyItemsNonNil(t *testing.T) {
	if got := invoiceListResponse(&model.CommerceInvoiceListOutput{}); got.Items == nil {
		t.Fatal("invoice items must be an empty array, not null")
	}
	if got := contractListResponse(&model.CommerceContractListOutput{}); got.Items == nil {
		t.Fatal("contract items must be an empty array, not null")
	}
}
