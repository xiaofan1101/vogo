package paymentconfig

import (
	"context"

	paymentconfigv1 "vogo/api/admin/commerce/paymentconfig/v1"
	"vogo/internal/model"
	commerceservice "vogo/internal/service/commerce"
)

// PaymentConfigResponse 组装收款配置；渠道类型名按请求语言翻译，「渠道名称」是平台填写的数据，原样返回。
func PaymentConfigResponse(ctx context.Context, output *model.CommercePaymentConfigOutput) *paymentconfigv1.CommercePaymentConfigRes {
	items := make([]paymentconfigv1.CommercePaymentProviderConfigItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, paymentconfigv1.CommercePaymentProviderConfigItem{
			Code: item.Code, TypeName: commerceservice.PaymentProviderTypeName(ctx, item.Code), Name: item.Name,
			Enabled: item.Enabled, ManualConfirm: item.ManualConfirm,
			AppId: item.AppId, NotifyUrl: item.NotifyUrl, GatewayUrl: item.GatewayUrl,
			BaseUrl: item.BaseUrl, MchId: item.MchId, MerchantSerialNo: item.MerchantSerialNo,
			CallbackSecretConfigured:     item.CallbackSecretConfigured,
			PrivateKeyConfigured:         item.PrivateKeyConfigured,
			AlipayPublicKeyConfigured:    item.AlipayPublicKeyConfigured,
			AppAuthTokenConfigured:       item.AppAuthTokenConfigured,
			MerchantPrivateKeyConfigured: item.MerchantPrivateKeyConfigured,
			ApiV3KeyConfigured:           item.ApiV3KeyConfigured,
			PlatformPublicKeyConfigured:  item.PlatformPublicKeyConfigured,
		})
	}
	return &paymentconfigv1.CommercePaymentConfigRes{Items: items}
}
