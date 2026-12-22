package level

import (
	"context"

	"vogo/api/admin/member/level/v1"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.memberSvc.LevelUpdate(ctx, mapMemberLevelUpdateInput(req))
	return &v1.UpdateRes{}, err
}
