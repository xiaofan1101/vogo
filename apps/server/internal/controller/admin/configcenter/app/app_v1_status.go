package app

import (
	"context"

	"vogo/api/admin/configcenter/app/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.configCenterSvc.AppStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
