package group

import (
	"context"

	"vogo/api/admin/member/group/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, c.memberSvc.GroupStatus(ctx, req.Ids, req.Status)
}
