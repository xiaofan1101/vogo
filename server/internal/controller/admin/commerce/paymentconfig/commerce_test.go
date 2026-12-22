package paymentconfig

import (
	"context"
	"testing"

	"vogo/internal/model"
)

func TestPaymentConfigResponsePreservesConfiguredFlags(t *testing.T) {
	got := PaymentConfigResponse(context.Background(), &model.CommercePaymentConfigOutput{Items: []model.CommercePaymentProviderConfigItem{{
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
