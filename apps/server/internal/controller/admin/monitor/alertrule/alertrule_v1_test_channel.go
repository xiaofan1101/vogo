package alertrule

import (
	"context"

	"vogo/api/admin/monitor/alertrule/v1"
)

func (c *ControllerV1) TestChannel(ctx context.Context, req *v1.TestChannelReq) (*v1.TestChannelRes, error) {
	receiverMasked, err := c.monitorSvc.AlertChannelTest(ctx, req.Channel, req.Receiver)
	if err != nil {
		return nil, err
	}
	return &v1.TestChannelRes{ReceiverMasked: receiverMasked}, nil
}
