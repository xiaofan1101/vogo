package dept

import (
	"context"

	"vogo/api/admin/system/dept/v1"
)

// Create 新增部门
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.deptSvc.Create(ctx, mapDeptCreateInput(req))
	return &v1.CreateRes{}, err
}
