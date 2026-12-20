package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// ChangePassword 修改当前用户密码
func (c *ControllerV1) ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (res *v1.ChangePasswordRes, err error) {
	err = c.userSvc.ChangePassword(ctx, req.OldPassword, req.NewPassword)
	return &v1.ChangePasswordRes{}, err
}
