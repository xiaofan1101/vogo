package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AuthReauth(ctx context.Context, req *v1.AuthReauthReq) (*v1.AuthReauthRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	grant, err := c.memberAuthSvc.ReauthenticatePassword(ctx, model.MemberCredentialInput{Auth: a, Action: req.Action, Password: req.Password})
	return &v1.AuthGrantRes{Grant: grant}, err
}
