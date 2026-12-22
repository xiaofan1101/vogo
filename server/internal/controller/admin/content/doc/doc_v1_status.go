package doc

import (
	"context"

	"vogo/api/admin/content/doc/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.cmsSvc.DocumentStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
