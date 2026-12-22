package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// Delete 删除用户
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.userSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
