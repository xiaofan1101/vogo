package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// Dept 批量调整用户部门
func (c *ControllerV1) Dept(ctx context.Context, req *v1.DeptReq) (res *v1.DeptRes, err error) {
	err = c.userSvc.SetDept(ctx, req.Ids, req.DeptId)
	return &v1.DeptRes{}, err
}
