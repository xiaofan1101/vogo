package deptmember

import (
	"context"

	"vogo/api/admin/system/deptmember/v1"
)

func (c *ControllerV1) MemberAssociate(ctx context.Context, in *v1.MemberAssociateReq) (*v1.MemberAssociateRes, error) {
	return &v1.MemberAssociateRes{}, c.employeeSvc.Associate(ctx, in.FromId, in.ToId, in.FromVersion, in.ToVersion)
}
