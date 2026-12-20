package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) MfaRecoveryCodes(ctx context.Context, req *v1.MfaRecoveryCodesReq) (*v1.MfaRecoveryCodesRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	codes, err := c.memberAuthSvc.MfaRegenerateRecoveryCodes(ctx, a, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.MfaRecoveryCodesRes{RecoveryCodes: codes}, nil
}
