package doc

import (
	"context"

	"vogo/api/admin/content/doc/v1"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.cmsSvc.DocumentList(ctx, &model.CmsArticleListInput{
		Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, CategoryId: req.CategoryId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: mapCmsDocumentItems(output.Items), Total: output.Total, TotalCapped: output.TotalCapped}, nil
}
