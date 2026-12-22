package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// MfaEnable 确认动态码并开启二次验证。
func (c *ControllerV1) MfaEnable(ctx context.Context, req *v1.MfaEnableReq) (*v1.MfaEnableRes, error) {
	codes, err := c.accountMfaSvc.Enable(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.MfaEnableRes{RecoveryCodes: codes}, nil
}
