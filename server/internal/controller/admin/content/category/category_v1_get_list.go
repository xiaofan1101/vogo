package category

import (
	"context"

	"vogo/api/admin/content/category/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "docCategory", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.cmsSvc.DocumentCategoryList(ctx, &model.CmsCategoryListInput{
		Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: mapCmsDocumentCategoryItems(output.Items), Total: output.Total}, nil
}
