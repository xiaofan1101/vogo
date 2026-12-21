package apps

import (
	"context"

	"vogo/api/admin/system/apps/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, c.openAPIManagementSvc.SetAppsStatus(ctx, req.Ids, req.Status)
}
