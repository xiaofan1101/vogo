package auth

import (
	"context"

	"vogo/api/admin/common/auth/v1"
	"vogo/internal/model"
)

// PasswordResetSendCode 发送找回密码验证码。
func (c *ControllerV1) PasswordResetSendCode(ctx context.Context, req *v1.PasswordResetSendCodeReq) (res *v1.PasswordResetSendCodeRes, err error) {
	output, err := c.authSvc.SendPasswordResetCode(ctx, model.AdminPasswordResetSendInput{TenantID: req.TenantId, Username: req.Username, Channel: req.Channel,
		CaptchaID: req.CaptchaId, CaptchaAnswer: req.CaptchaAnswer})
	if err != nil {
		return nil, err
	}
	return &v1.PasswordResetSendCodeRes{Message: output.Message, RetryAfterSeconds: output.RetryAfterSeconds}, nil
}
