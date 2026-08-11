package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/service"
)

var AccountLock = cAccountLock{}

type cAccountLock struct{}

func (c *cAccountLock) List(ctx context.Context, req *v1.AccountLockListReq) (*v1.AccountLockListRes, error) {
	return service.AuthLock().List(ctx, req)
}

func (c *cAccountLock) Unlock(ctx context.Context, req *v1.AccountLockUnlockReq) (*v1.AccountLockUnlockRes, error) {
	if err := service.AuthLock().Unlock(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.AccountLockUnlockRes{}, nil
}
