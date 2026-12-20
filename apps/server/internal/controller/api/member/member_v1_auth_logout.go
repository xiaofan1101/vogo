package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AuthLogout(ctx context.Context, req *v1.AuthLogoutReq) (*v1.AuthLogoutRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = c.memberAuthSvc.Logout(ctx, a)
	return &v1.AuthEmptyRes{}, err
}
