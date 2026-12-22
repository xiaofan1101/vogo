package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AuthBind(ctx context.Context, req *v1.AuthBindReq) (*v1.AuthBindRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = c.memberAuthSvc.Bind(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, NewGrant: req.NewGrant, Verifier: req.Verifier})
	return &v1.AuthEmptyRes{}, err
}
