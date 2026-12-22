package dictdata

import (
	"context"

	"vogo/api/admin/system/dictdata/v1"
)

// Create 新增字典数据
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.dictDataSvc.Create(ctx, mapDictDataCreateInput(req))
	return &v1.CreateRes{}, err
}
