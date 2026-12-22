package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) MfaStatus(ctx context.Context, req *v1.MfaStatusReq) (*v1.MfaStatusRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, false, true)
	if err != nil {
		return nil, err
	}
	out, err := c.memberAuthSvc.MfaStatus(ctx, a)
	if err != nil {
		return nil, err
	}
	return &v1.MfaStatusRes{Required: out.Required, Enabled: out.Enabled, RecoveryCodesLeft: out.RecoveryCodesLeft}, nil
}
