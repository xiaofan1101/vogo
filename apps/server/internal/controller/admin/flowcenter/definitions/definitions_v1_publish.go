package definitions

import (
	"context"

	"vogo/api/admin/flowcenter/definitions/v1"
)

func (c *ControllerV1) Publish(ctx context.Context, r *v1.PublishReq) (*v1.PublishRes, error) {
	return &v1.PublishRes{}, c.flowCenterSvc.Publish(ctx, r.ID, r.Revision)
}
