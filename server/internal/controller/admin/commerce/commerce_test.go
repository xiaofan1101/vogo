package commerce

import (
	"context"
	"reflect"
	"testing"

	admincommercecontractctrl "vogo/internal/controller/admin/commerce/contract"
	admincommerceinvoicectrl "vogo/internal/controller/admin/commerce/invoice"
	admincommerceorderctrl "vogo/internal/controller/admin/commerce/order"
	admincommercepaymentctrl "vogo/internal/controller/admin/commerce/payment"
	admincommercepaymentconfigctrl "vogo/internal/controller/admin/commerce/paymentconfig"
	admincommercerefundctrl "vogo/internal/controller/admin/commerce/refund"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
)

func englishContext() context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
}

// 渠道类型名是后端定义的名称，按请求语言翻译；「渠道名称」是平台填写的数据，原样返回；不认识的渠道显示编码，未支付的订单为空。
func TestPaymentProviderTypeNamesFollowRequestLanguage(t *testing.T) {
	ctx := englishContext()
	configs := admincommercepaymentconfigctrl.PaymentConfigResponse(ctx, &model.CommercePaymentConfigOutput{Items: []model.CommercePaymentProviderConfigItem{
		{Code: "alipay", Name: "支付宝"}, {Code: "offline", Name: "对公转账"},
	}})
	if got := []string{configs.Items[0].TypeName, configs.Items[1].TypeName}; !reflect.DeepEqual(got, []string{"Alipay", "Offline payment"}) {
		t.Fatalf("config type names = %v", got)
	}
	if configs.Items[1].Name != "对公转账" {
		t.Fatalf("channel name must be returned as entered, got %q", configs.Items[1].Name)
	}
	payments := admincommercepaymentctrl.PaymentListResponse(ctx, &model.CommercePaymentListOutput{Items: []model.CommercePaymentItem{{Provider: "wechat_pay"}, {Provider: "legacy"}}})
	if got := []string{payments.Items[0].ProviderTypeName, payments.Items[1].ProviderTypeName}; !reflect.DeepEqual(got, []string{"WeChat Pay", "legacy"}) {
		t.Fatalf("payment type names = %v", got)
	}
	refunds := admincommercerefundctrl.RefundListResponse(ctx, &model.CommerceRefundListOutput{Items: []model.CommerceRefundItem{{Provider: "generic_hmac"}}})
	if refunds.Items[0].ProviderTypeName != "Generic HMAC payment" {
		t.Fatalf("refund type name = %q", refunds.Items[0].ProviderTypeName)
	}
	orders := admincommerceorderctrl.OrderListResponse(ctx, &model.CommerceOrderListOutput{Items: []model.CommerceOrderItem{{PayMethod: ""}}})
	if orders.Items[0].PayMethodTypeName != "" {
		t.Fatalf("an unpaid order has no channel type name, got %q", orders.Items[0].PayMethodTypeName)
	}
}

func TestListResponsesKeepEmptyItemsNonNil(t *testing.T) {
	if got := admincommerceinvoicectrl.InvoiceListResponse(&model.CommerceInvoiceListOutput{}); got.Items == nil {
		t.Fatal("invoice items must be an empty array, not null")
	}
	if got := admincommercecontractctrl.ContractListResponse(&model.CommerceContractListOutput{}); got.Items == nil {
		t.Fatal("contract items must be an empty array, not null")
	}
}
