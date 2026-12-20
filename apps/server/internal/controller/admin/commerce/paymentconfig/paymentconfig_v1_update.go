package paymentconfig

import (
	"context"

	"vogo/api/admin/commerce/paymentconfig/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	_, err = c.commerceSvc.PaymentConfigUpdate(ctx, &model.CommercePaymentConfigUpdateInput{
		Code: req.Code, Name: req.Name, Enabled: req.Enabled, ManualConfirm: req.ManualConfirm,
		AppId: req.AppId, NotifyUrl: req.NotifyUrl, GatewayUrl: req.GatewayUrl,
		PrivateKey: req.PrivateKey, AlipayPublicKey: req.AlipayPublicKey, AppAuthToken: req.AppAuthToken,
		BaseUrl: req.BaseUrl, MchId: req.MchId, MerchantSerialNo: req.MerchantSerialNo,
		MerchantPrivateKey: req.MerchantPrivateKey, ApiV3Key: req.ApiV3Key,
		PlatformPublicKey: req.PlatformPublicKey, CallbackSecret: req.CallbackSecret,
	})
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{}, nil
}
