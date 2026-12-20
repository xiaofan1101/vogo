package callback

import (
	"context"

	"vogo/api/admin/commerce/callback/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) PaymentCallback(ctx context.Context, req *v1.PaymentCallbackReq) (res *v1.PaymentCallbackRes, err error) {
	output, err := c.commerceSvc.PaymentCallback(ctx, &model.CommercePaymentCallbackInput{
		Provider: req.Provider, OrderId: req.OrderId, ProviderTradeNo: req.ProviderTradeNo,
		AmountCents: req.AmountCents, Timestamp: req.Timestamp, Nonce: req.Nonce, Signature: req.Signature,
	})
	if err != nil {
		return nil, err
	}
	return &v1.PaymentCallbackRes{OrderId: output.OrderId, Status: output.Status, ExpireAt: output.ExpireAt}, nil
}
