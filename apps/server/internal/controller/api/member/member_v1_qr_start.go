package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) QRStart(ctx context.Context, req *v1.QRStartReq) (*v1.QRStartRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapQR(c.memberAuthSvc.QRStart(ctx, model.MemberQRStartInput{ProviderID: req.ProviderID, PollChallenge: req.PollChallenge, CompletionChallenge: req.CompletionChallenge, Origin: memberOrigin(ctx), DeviceHint: req.DeviceHint}))
}
