package channels

import (
	"context"

	"vogo/api/admin/commerce/channels/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.commerceSvc.PaymentChannelList(ctx, &model.CommercePaymentChannelListInput{})
	if err != nil {
		return nil, err
	}
	return paymentChannelListResponse(output), nil
}
