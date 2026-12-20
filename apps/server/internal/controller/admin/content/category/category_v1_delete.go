package category

import (
	"context"

	"vogo/api/admin/content/category/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	err := c.cmsSvc.DocumentCategoryDelete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
