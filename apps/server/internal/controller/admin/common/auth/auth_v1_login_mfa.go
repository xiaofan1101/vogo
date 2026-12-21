package auth

import (
	"context"

	"vogo/api/admin/common/auth/v1"
	"vogo/internal/model"
)

// LoginMfa 登录第二步：提交票据和动态码或恢复码，通过后写入会话 Cookie。
func (c *ControllerV1) LoginMfa(ctx context.Context, req *v1.LoginMfaReq) (res *v1.LoginMfaRes, err error) {
	output, err := c.authSvc.VerifyLoginMfa(ctx, model.LoginMfaInput{Ticket: req.Ticket, Code: req.Code})
	if err != nil {
		return nil, err
	}
	return mapLoginOutput(ctx, output)
}
