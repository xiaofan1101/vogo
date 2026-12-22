package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/service/system/protection"
)

// Create 新增用户
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = c.userSvc.Create(ctx, mapUserCreateInput(req))
	return &v1.CreateRes{}, err
}
