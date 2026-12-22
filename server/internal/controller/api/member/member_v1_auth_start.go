package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AuthStart(ctx context.Context, req *v1.AuthStartReq) (*v1.AuthStartRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthStart(c.memberAuthSvc.Start(ctx, model.MemberAuthStartInput{Auth: a, ProviderID: req.ProviderID, Purpose: req.Purpose, Action: req.Action, Scene: req.Scene, Challenge: req.Challenge, Origin: memberOrigin(ctx)}))
}
