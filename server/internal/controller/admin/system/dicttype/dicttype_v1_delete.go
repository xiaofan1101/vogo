package dicttype

import (
	"context"

	"vogo/api/admin/system/dicttype/v1"
)

// Delete 删除字典类型
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.dictTypeSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
