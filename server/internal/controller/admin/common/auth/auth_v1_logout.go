package auth

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/common/auth/v1"
)

// Logout 退出登录
func (c *ControllerV1) Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error) {
	if err = logout(ctx, ghttp.RequestFromCtx(ctx), c.onlineSvc.LogoutSession); err != nil {
		return nil, err
	}
	return &v1.LogoutRes{}, nil
}
