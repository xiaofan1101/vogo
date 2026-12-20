package post

import (
	"context"

	"vogo/api/admin/system/post/v1"
)

// Status 修改岗位状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	err = c.postSvc.SetStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
