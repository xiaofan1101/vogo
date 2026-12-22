package dept

import (
	"context"

	"vogo/api/admin/system/dept/v1"
)

// Delete 删除部门
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.deptSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
