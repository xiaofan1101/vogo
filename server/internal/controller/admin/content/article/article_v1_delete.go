package article

import (
	"context"

	"vogo/api/admin/content/article/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.cmsSvc.ArticleDelete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
