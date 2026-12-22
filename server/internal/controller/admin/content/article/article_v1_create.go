package article

import (
	"context"

	"vogo/api/admin/content/article/v1"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.cmsSvc.ArticleCreate(ctx, mapCmsArticleCreateInput(req))
	return &v1.CreateRes{}, err
}
