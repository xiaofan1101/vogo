package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
)

// PasswordForgotSend 发送会员找回密码验证码。
func (c *ControllerV1) PasswordForgotSend(ctx context.Context, req *v1.PasswordForgotSendReq) (*v1.PasswordForgotSendRes, error) {
	if err := c.credentialSite(ctx, req.TenantId, true); err != nil {
		return nil, err
	}
	output, err := c.memberSvc.SendPasswordResetCode(ctx, model.MemberPasswordResetSendInput{TenantID: req.TenantId, Host: bizctx.Host(ctx),
		Channel: req.Channel, Phone: req.Phone, Username: req.Username, CaptchaID: req.CaptchaId, CaptchaAnswer: req.CaptchaAnswer})
	if err != nil {
		return nil, err
	}
	return &v1.PasswordForgotSendRes{Message: output.Message, RetryAfterSeconds: output.RetryAfterSeconds}, nil
}
