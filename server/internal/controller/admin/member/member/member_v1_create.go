package member

import (
	"context"

	"vogo/api/admin/member/member/v1"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.memberSvc.Create(ctx, mapMemberCreateInput(req))
	return &v1.CreateRes{}, err
}
