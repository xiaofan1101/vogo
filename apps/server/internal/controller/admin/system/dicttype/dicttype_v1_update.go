package dicttype

import (
	"context"

	"vogo/api/admin/system/dicttype/v1"
)

// Update 修改字典类型
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.dictTypeSvc.Update(ctx, mapDictTypeUpdateInput(req))
	return &v1.UpdateRes{}, err
}
