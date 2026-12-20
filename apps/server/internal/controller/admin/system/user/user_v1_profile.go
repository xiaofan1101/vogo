package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

func (c *ControllerV1) Profile(ctx context.Context, req *v1.ProfileReq) (*v1.ProfileRes, error) {
	profile, err := c.userSvc.GetCurrentProfile(ctx)
	if err != nil {
		return nil, err
	}
	return MapUserProfile(profile), nil
}
