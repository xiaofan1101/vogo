package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// Status 修改用户状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	err = c.userSvc.SetStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
