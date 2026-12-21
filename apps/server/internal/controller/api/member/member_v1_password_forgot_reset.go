package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
)

// PasswordForgotReset 会员用验证码重置密码。
func (c *ControllerV1) PasswordForgotReset(ctx context.Context, req *v1.PasswordForgotResetReq) (*v1.PasswordForgotResetRes, error) {
	if err := c.credentialSite(ctx, req.TenantId, true); err != nil {
		return nil, err
	}
	err := c.memberSvc.ResetPasswordByCode(ctx, model.MemberPasswordResetInput{TenantID: req.TenantId, Host: bizctx.Host(ctx),
		Channel: req.Channel, Phone: req.Phone, Username: req.Username, Code: req.Code, Invitation: req.Invitation, NewPassword: req.NewPassword})
	if err != nil {
		return nil, err
	}
	return &v1.PasswordForgotResetRes{}, nil
}
