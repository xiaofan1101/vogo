package post

import (
	"context"

	"vogo/api/admin/system/post/v1"
)

// Create 新增岗位
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.postSvc.Create(ctx, mapPostCreateInput(req))
	return &v1.CreateRes{}, err
}
