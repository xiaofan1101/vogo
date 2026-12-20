package menu

import (
	"context"

	"vogo/api/admin/member/menu/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &v1.DeleteRes{}, c.memberSvc.MenuDelete(ctx, req.Ids)
}
