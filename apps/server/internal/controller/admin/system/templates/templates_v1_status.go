package templates

import (
	"context"

	"vogo/api/admin/system/templates/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, c.notificationCenterSvc.TemplateStatus(ctx, req.Ids, req.Status)
}
