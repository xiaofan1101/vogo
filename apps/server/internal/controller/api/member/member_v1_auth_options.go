package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AuthOptions(ctx context.Context, req *v1.AuthOptionsReq) (*v1.AuthOptionsRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, false, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthOptions(c.memberAuthSvc.Options(ctx))
}
