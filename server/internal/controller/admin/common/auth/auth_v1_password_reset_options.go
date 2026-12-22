package auth

import (
	"context"

	"vogo/api/admin/common/auth/v1"
)

// PasswordResetOptions 返回租户可用的找回密码方式。
func (c *ControllerV1) PasswordResetOptions(ctx context.Context, req *v1.PasswordResetOptionsReq) (res *v1.PasswordResetOptionsRes, err error) {
	options := c.authSvc.PasswordResetOptions(ctx, req.TenantId)
	return &v1.PasswordResetOptionsRes{Email: options.Email, Sms: options.SMS}, nil
}
