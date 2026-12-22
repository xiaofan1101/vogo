package category

import (
	"context"

	"vogo/api/admin/content/category/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.cmsSvc.DocumentCategoryStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
