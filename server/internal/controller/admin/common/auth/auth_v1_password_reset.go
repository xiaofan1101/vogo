package auth

import (
	"context"

	"vogo/api/admin/common/auth/v1"
	"vogo/internal/model"
)

// PasswordReset 用验证码重置密码。
func (c *ControllerV1) PasswordReset(ctx context.Context, req *v1.PasswordResetReq) (res *v1.PasswordResetRes, err error) {
	if err = c.authSvc.ResetPasswordByCode(ctx, model.AdminPasswordResetInput{TenantID: req.TenantId, Username: req.Username, Code: req.Code, Invitation: req.Invitation, NewPassword: req.NewPassword}); err != nil {
		return nil, err
	}
	return &v1.PasswordResetRes{}, nil
}
