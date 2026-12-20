package group

import (
	"context"

	"vogo/api/admin/member/group/v1"
)

func (c *ControllerV1) SetMembers(ctx context.Context, req *v1.SetMembersReq) (*v1.SetMembersRes, error) {
	return &v1.SetMembersRes{}, c.memberSvc.SetGroup(ctx, req.MemberIds, req.GroupId)
}
