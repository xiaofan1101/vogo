package auth

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/common/auth/v1"
)

func (c *ControllerV1) IdentityPassword(ctx context.Context, in *v1.IdentityPasswordReq) (*v1.IdentityPasswordRes, error) {
	if err := validateIdentityRequestOrigin(ctx, ghttp.RequestFromCtx(ctx)); err != nil {
		return nil, err
	}
	out, err := c.identitySourceSvc.PasswordLogin(ctx, in.Id, in.Username, in.Password)
	if err != nil {
		return nil, err
	}
	result, err := mapLoginOutput(ctx, out)
	if err != nil {
		return nil, err
	}
	res := v1.IdentityPasswordRes(*result)
	return &res, nil
}
