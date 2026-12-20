package dept

import (
	"context"

	"vogo/api/admin/system/dept/v1"
)

// Update 修改部门
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.deptSvc.Update(ctx, mapDeptUpdateInput(req))
	return &v1.UpdateRes{}, err
}
