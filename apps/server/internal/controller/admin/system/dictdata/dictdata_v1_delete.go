package dictdata

import (
	"context"

	"vogo/api/admin/system/dictdata/v1"
)

// Delete 删除字典数据
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.dictDataSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
