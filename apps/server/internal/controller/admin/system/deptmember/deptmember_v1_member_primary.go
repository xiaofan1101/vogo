package deptmember

import (
	"context"

	"vogo/api/admin/system/deptmember/v1"
)

func (c *ControllerV1) MemberPrimary(ctx context.Context, in *v1.MemberPrimaryReq) (*v1.MemberPrimaryRes, error) {
	return &v1.MemberPrimaryRes{}, c.employeeSvc.SetPrimary(ctx, in.Id, in.Version, in.DeptId)
}
