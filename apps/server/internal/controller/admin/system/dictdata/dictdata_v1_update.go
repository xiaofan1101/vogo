package dictdata

import (
	"context"

	"vogo/api/admin/system/dictdata/v1"
)

// Update 修改字典数据
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.dictDataSvc.Update(ctx, mapDictDataUpdateInput(req))
	return &v1.UpdateRes{}, err
}
