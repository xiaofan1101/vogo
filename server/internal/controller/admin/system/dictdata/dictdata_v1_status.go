package dictdata

import (
	"context"

	"vogo/api/admin/system/dictdata/v1"
)

// Status 修改字典数据状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	err = c.dictDataSvc.SetStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
