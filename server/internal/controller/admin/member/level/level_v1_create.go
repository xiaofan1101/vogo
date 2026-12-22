package level

import (
	"context"

	"vogo/api/admin/member/level/v1"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.memberSvc.LevelCreate(ctx, mapMemberLevelCreateInput(req))
	return &v1.CreateRes{}, err
}
