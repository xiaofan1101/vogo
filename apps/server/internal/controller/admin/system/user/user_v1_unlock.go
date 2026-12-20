package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/service/accountsecurity"
)

// Unlock 解除用户登录锁定
func (c *ControllerV1) Unlock(ctx context.Context, req *v1.UnlockReq) (res *v1.UnlockRes, err error) {
	err = c.userSvc.Unlock(ctx, req.Id)
	if err == nil {
		accountsecurity.RecordCompleted(ctx, false, "unlock", req.Id)
	}
	return &v1.UnlockRes{}, err
}
