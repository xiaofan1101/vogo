package item

import (
	"context"

	"vogo/api/admin/configcenter/item/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.configCenterSvc.ItemStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
