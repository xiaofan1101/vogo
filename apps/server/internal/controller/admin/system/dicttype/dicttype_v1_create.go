package dicttype

import (
	"context"

	"vogo/api/admin/system/dicttype/v1"
)

// Create 新增字典类型
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.dictTypeSvc.Create(ctx, mapDictTypeCreateInput(req))
	return &v1.CreateRes{}, err
}
