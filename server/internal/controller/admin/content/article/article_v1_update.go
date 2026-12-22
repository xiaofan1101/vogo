package article

import (
	"context"

	"vogo/api/admin/content/article/v1"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.cmsSvc.ArticleUpdate(ctx, mapCmsArticleUpdateInput(req))
	return &v1.UpdateRes{}, err
}
