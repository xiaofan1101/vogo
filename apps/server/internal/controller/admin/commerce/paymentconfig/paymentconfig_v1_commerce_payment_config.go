package paymentconfig

import (
	"context"

	"vogo/api/admin/commerce/paymentconfig/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) CommercePaymentConfig(ctx context.Context, req *v1.CommercePaymentConfigReq) (res *v1.CommercePaymentConfigRes, err error) {
	output, err := c.commerceSvc.PaymentConfig(ctx, &model.CommercePaymentConfigInput{})
	if err != nil {
		return nil, err
	}
	return PaymentConfigResponse(ctx, output), nil
}
