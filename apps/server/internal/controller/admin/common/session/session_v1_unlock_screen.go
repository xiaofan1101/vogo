package session

import (
	"context"

	"vogo/api/admin/common/session/v1"
)

// UnlockScreen 锁屏解锁：核对当前账号的登录密码。
func (c *ControllerV1) UnlockScreen(ctx context.Context, req *v1.UnlockScreenReq) (res *v1.UnlockScreenRes, err error) {
	if err = c.authSvc.UnlockScreen(ctx, req.Password); err != nil {
		return nil, err
	}
	return &v1.UnlockScreenRes{}, nil
}
