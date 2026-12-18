package common

import (
	"context"

	v1 "vogo/api/admin/common"
	"vogo/internal/model"
	systemauth "vogo/internal/service/system/auth"
)

// PasswordResetOptions 返回租户可用的找回密码方式。
func (c *cAuth) PasswordResetOptions(ctx context.Context, req *v1.PasswordResetOptionsReq) (res *v1.PasswordResetOptionsRes, err error) {
	options := systemauth.Auth().PasswordResetOptions(ctx, req.TenantId)
	return &v1.PasswordResetOptionsRes{Email: options.Email, Sms: options.SMS}, nil
}

// PasswordResetSendCode 发送找回密码验证码。
func (c *cAuth) PasswordResetSendCode(ctx context.Context, req *v1.PasswordResetSendCodeReq) (res *v1.PasswordResetSendCodeRes, err error) {
	output, err := systemauth.Auth().SendPasswordResetCode(ctx, model.AdminPasswordResetSendInput{TenantID: req.TenantId, Username: req.Username, Channel: req.Channel,
		CaptchaID: req.CaptchaId, CaptchaAnswer: req.CaptchaAnswer})
	if err != nil {
		return nil, err
	}
	return &v1.PasswordResetSendCodeRes{Message: output.Message, RetryAfterSeconds: output.RetryAfterSeconds}, nil
}

// PasswordReset 用验证码重置密码。
func (c *cAuth) PasswordReset(ctx context.Context, req *v1.PasswordResetReq) (res *v1.PasswordResetRes, err error) {
	if err = systemauth.Auth().ResetPasswordByCode(ctx, model.AdminPasswordResetInput{TenantID: req.TenantId, Username: req.Username, Code: req.Code, Invitation: req.Invitation, NewPassword: req.NewPassword}); err != nil {
		return nil, err
	}
	return &v1.PasswordResetRes{}, nil
}
