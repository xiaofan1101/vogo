package user

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/consts"
)

// GetUserInfo 获取当前用户信息
func (c *ControllerV1) GetUserInfo(ctx context.Context, req *v1.GetUserInfoReq) (res *v1.GetUserInfoRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	output, err := c.userSvc.GetUserInfo(ctx, userId)
	if err != nil {
		return nil, err
	}
	return mapUserInfoOutput(output), nil
}
