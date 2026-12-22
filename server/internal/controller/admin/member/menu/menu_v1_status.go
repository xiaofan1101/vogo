package menu

import (
	"context"

	"vogo/api/admin/member/menu/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, c.memberSvc.MenuStatus(ctx, req.Ids, req.Status)
}
