package points

import (
	"context"

	"vogo/api/admin/member/points/v1"
)

func (c *ControllerV1) Adjust(ctx context.Context, req *v1.AdjustReq) (res *v1.AdjustRes, err error) {
	output, err := c.memberSvc.AdjustPoints(ctx, mapMemberPointsAdjustInput(req))
	if err != nil {
		return nil, err
	}
	return &v1.AdjustRes{LogID: output.LogID, Balance: output.Balance}, nil
}
