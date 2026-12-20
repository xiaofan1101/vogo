package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/service/accountsecurity"
)

// Lock 手动锁定用户
func (c *ControllerV1) Lock(ctx context.Context, req *v1.LockReq) (res *v1.LockRes, err error) {
	err = c.userSvc.Lock(ctx, req.Id, req.LockedUntil)
	if err == nil {
		accountsecurity.RecordCompleted(ctx, false, "lock", req.Id)
	}
	return &v1.LockRes{}, err
}
