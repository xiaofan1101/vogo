package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) MfaEnable(ctx context.Context, req *v1.MfaEnableReq) (*v1.MfaEnableRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	codes, err := c.memberAuthSvc.MfaEnable(ctx, a, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.MfaRecoveryCodesRes{RecoveryCodes: codes}, nil
}
