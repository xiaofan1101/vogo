package article

import (
	"context"

	"vogo/api/admin/content/article/v1"
	"vogo/internal/library/pgmodel"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.cmsSvc.ArticleList(ctx, mapCmsArticleListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCmsArticleListOutput(output), nil
}
