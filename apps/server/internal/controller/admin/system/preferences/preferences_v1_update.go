package preferences

import (
	"context"

	"vogo/api/admin/system/preferences/v1"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	return &v1.UpdateRes{}, c.userSvc.UpdatePreferences(ctx, req.Preferences)
}
