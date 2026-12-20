package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/service/accountsecurity"
)

// ResetPassword 重置密码
func (c *ControllerV1) ResetPassword(ctx context.Context, req *v1.ResetPasswordReq) (res *v1.ResetPasswordRes, err error) {
	err = c.userSvc.ResetPassword(ctx, req.Ids, req.Password, req.OperatorCode)
	if err == nil {
		accountsecurity.RecordCompleted(ctx, false, "reset-password", req.Ids...)
	}
	return &v1.ResetPasswordRes{}, err
}
