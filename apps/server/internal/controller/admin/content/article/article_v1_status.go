package article

import (
	"context"

	"vogo/api/admin/content/article/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	err = c.cmsSvc.ArticleStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
