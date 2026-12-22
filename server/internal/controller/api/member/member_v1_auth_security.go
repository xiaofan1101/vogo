package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AuthSecurity(ctx context.Context, req *v1.AuthSecurityReq) (*v1.AuthSecurityRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, false, true)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthSecurity(c.memberAuthSvc.Security(ctx, a))
}
