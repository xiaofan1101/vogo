package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AuthSetPassword(ctx context.Context, req *v1.AuthSetPasswordReq) (*v1.AuthSetPasswordRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = c.memberAuthSvc.SetPassword(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, NewPassword: req.Password})
	return &v1.AuthEmptyRes{}, err
}
