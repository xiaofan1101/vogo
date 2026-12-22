package member

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) QRCancel(ctx context.Context, req *v1.QRCancelReq) (*v1.QRCancelRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapQR(c.memberAuthSvc.QRStatus(ctx, req.ID, ghttp.RequestFromCtx(ctx).GetHeader("X-Member-QR-Proof"), true))
}
