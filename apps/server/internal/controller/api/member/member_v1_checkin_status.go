package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) CheckinStatus(ctx context.Context, req *v1.CheckinStatusReq) (*v1.CheckinStatusRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := c.memberSvc.PortalCheckinStatus(ctx, auth)
	if err != nil {
		return nil, err
	}
	return &v1.CheckinStatusRes{CheckedIn: output.CheckedIn, CheckinDate: output.CheckinDate, RewardPoints: output.RewardPoints, Points: output.Points}, nil
}
