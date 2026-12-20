package preferences

import (
	"context"

	"vogo/api/admin/system/preferences/v1"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	preferences, err := c.userSvc.GetPreferences(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetOneRes{Preferences: preferences}, nil
}
