package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) Checkin(ctx context.Context, req *v1.CheckinReq) (*v1.CheckinRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := c.memberSvc.PortalCheckin(ctx, auth)
	if err != nil {
		return nil, err
	}
	return &v1.CheckinRes{CheckedIn: output.CheckedIn, CheckinDate: output.CheckinDate, RewardPoints: output.RewardPoints, Points: output.Points}, nil
}
