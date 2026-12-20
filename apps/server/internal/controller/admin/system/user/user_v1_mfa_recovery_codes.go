package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// MfaRecoveryCodes 重新生成恢复码。
func (c *ControllerV1) MfaRecoveryCodes(ctx context.Context, req *v1.MfaRecoveryCodesReq) (*v1.MfaRecoveryCodesRes, error) {
	codes, err := c.accountMfaSvc.RegenerateRecoveryCodes(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.MfaRecoveryCodesRes{RecoveryCodes: codes}, nil
}
