package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/library/bizctx"
)

// PasswordForgotOptions 返回会员可用的找回密码方式。
func (c *ControllerV1) PasswordForgotOptions(ctx context.Context, req *v1.PasswordForgotOptionsReq) (*v1.PasswordForgotOptionsRes, error) {
	if err := c.credentialSite(ctx, req.TenantId, false); err != nil {
		return nil, err
	}
	output, err := c.memberSvc.PasswordResetOptions(ctx, req.TenantId, bizctx.Host(ctx))
	if err != nil {
		return nil, err
	}
	return &v1.PasswordForgotOptionsRes{Sms: output.SMS, Email: output.Email}, nil
}
