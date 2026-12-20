package post

import (
	"context"

	"vogo/api/admin/system/post/v1"
)

// Update 修改岗位
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.postSvc.Update(ctx, mapPostUpdateInput(req))
	return &v1.UpdateRes{}, err
}
