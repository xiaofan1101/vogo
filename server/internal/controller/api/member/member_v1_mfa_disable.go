package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) MfaDisable(ctx context.Context, req *v1.MfaDisableReq) (*v1.MfaDisableRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	return &v1.AuthEmptyRes{}, c.memberAuthSvc.MfaDisable(ctx, a, req.Code)
}
