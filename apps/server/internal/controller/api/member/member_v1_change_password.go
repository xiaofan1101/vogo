package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (*v1.ChangePasswordRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	err = c.memberSvc.PortalChangePassword(ctx, &model.MemberPortalChangePasswordInput{MemberPortalAuthenticatedInput: auth,
		OldPassword: req.OldPassword, NewPassword: req.NewPassword})
	return &v1.ChangePasswordRes{}, err
}
