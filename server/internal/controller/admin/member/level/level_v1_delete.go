package level

import (
	"context"

	"vogo/api/admin/member/level/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.memberSvc.LevelDelete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
