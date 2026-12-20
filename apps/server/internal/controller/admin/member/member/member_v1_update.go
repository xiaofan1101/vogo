package member

import (
	"context"

	"vogo/api/admin/member/member/v1"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.memberSvc.Update(ctx, mapMemberUpdateInput(req))
	return &v1.UpdateRes{}, err
}
