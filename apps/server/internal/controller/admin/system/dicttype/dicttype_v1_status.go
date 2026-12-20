package dicttype

import (
	"context"

	"vogo/api/admin/system/dicttype/v1"
)

// Status 修改字典类型状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	err = c.dictTypeSvc.SetStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
