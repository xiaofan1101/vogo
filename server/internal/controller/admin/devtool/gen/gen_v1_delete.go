package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
)

// Delete 删除生成配置
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.genSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
