package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) QRMobileStart(ctx context.Context, req *v1.QRMobileStartReq) (*v1.QRMobileStartRes, error) {
	ctx, a, err := c.memberBoundary(ctx, true, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthStart(c.memberAuthSvc.QRMobileStart(ctx, req.Ticket, req.Challenge))
}
