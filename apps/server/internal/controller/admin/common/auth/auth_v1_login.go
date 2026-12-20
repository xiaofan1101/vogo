package auth

import (
	"context"

	"vogo/api/admin/common/auth/v1"
	"vogo/internal/model"
)

// Login 用户登录。账号开启了二次验证时只返回票据，凭票据调用 VerifyMfa 完成登录。
func (c *ControllerV1) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	output, err := c.authSvc.Login(ctx, model.LoginInput{
		Username: req.Username, Password: req.Password, TenantID: req.TenantId,
		CaptchaID: req.CaptchaId, CaptchaAnswer: req.CaptchaAnswer,
	})
	if err != nil {
		return nil, err
	}
	return mapLoginOutput(output), nil
}
