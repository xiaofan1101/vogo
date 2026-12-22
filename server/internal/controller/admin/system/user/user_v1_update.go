package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/service/system/protection"
)

// Update 修改用户
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = c.userSvc.Update(ctx, mapUserUpdateInput(req))
	return &v1.UpdateRes{}, err
}
