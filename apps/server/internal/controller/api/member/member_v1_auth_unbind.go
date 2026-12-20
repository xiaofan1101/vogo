package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AuthUnbind(ctx context.Context, req *v1.AuthUnbindReq) (*v1.AuthUnbindRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = c.memberAuthSvc.Unbind(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, IdentityID: req.IdentityID})
	return &v1.AuthEmptyRes{}, err
}
