package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	memberservice "vogo/internal/service/member"
)

// PasswordForgotOptions 返回会员可用的找回密码方式。
func (c *cMember) PasswordForgotOptions(ctx context.Context, req *v1.PasswordForgotOptionsReq) (*v1.PasswordForgotOptionsRes, error) {
	output, err := memberservice.Member().PasswordResetOptions(ctx, req.TenantId, bizctx.Host(ctx))
	if err != nil {
		return nil, err
	}
	return &v1.PasswordForgotOptionsRes{Sms: output.SMS, Email: output.Email}, nil
}

// PasswordForgotSend 发送会员找回密码验证码。
func (c *cMember) PasswordForgotSend(ctx context.Context, req *v1.PasswordForgotSendReq) (*v1.PasswordForgotSendRes, error) {
	output, err := memberservice.Member().SendPasswordResetCode(ctx, model.MemberPasswordResetSendInput{TenantID: req.TenantId, Host: bizctx.Host(ctx),
		Channel: req.Channel, Phone: req.Phone, Username: req.Username, CaptchaID: req.CaptchaId, CaptchaAnswer: req.CaptchaAnswer})
	if err != nil {
		return nil, err
	}
	return &v1.PasswordForgotSendRes{Message: output.Message, RetryAfterSeconds: output.RetryAfterSeconds}, nil
}

// PasswordForgotReset 会员用验证码重置密码。
func (c *cMember) PasswordForgotReset(ctx context.Context, req *v1.PasswordForgotResetReq) (*v1.PasswordForgotResetRes, error) {
	err := memberservice.Member().ResetPasswordByCode(ctx, model.MemberPasswordResetInput{TenantID: req.TenantId, Host: bizctx.Host(ctx),
		Channel: req.Channel, Phone: req.Phone, Username: req.Username, Code: req.Code, Invitation: req.Invitation, NewPassword: req.NewPassword})
	if err != nil {
		return nil, err
	}
	return &v1.PasswordForgotResetRes{}, nil
}
