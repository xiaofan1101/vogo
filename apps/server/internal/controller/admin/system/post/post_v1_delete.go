package post

import (
	"context"

	"vogo/api/admin/system/post/v1"
)

// Delete 删除岗位
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.postSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
