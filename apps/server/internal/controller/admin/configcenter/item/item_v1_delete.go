package item

import (
	"context"

	"vogo/api/admin/configcenter/item/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	err := c.configCenterSvc.ItemDelete(ctx, req.NamespaceId, req.Ids)
	return &v1.DeleteRes{}, err
}
