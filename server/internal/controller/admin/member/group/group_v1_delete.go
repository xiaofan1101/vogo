package group

import (
	"context"

	"vogo/api/admin/member/group/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &v1.DeleteRes{}, c.memberSvc.GroupDelete(ctx, req.Ids)
}
