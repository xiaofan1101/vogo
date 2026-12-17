package content

import (
	"context"
	"vogo/internal/library/pgmodel"

	v1 "vogo/api/admin/content"
	contentservice "vogo/internal/service/content"
)

var Cms = cCms{}

type cCms struct{}

func (c *cCms) ArticleList(ctx context.Context, req *v1.CmsArticleListReq) (res *v1.CmsArticleListRes, err error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := contentservice.Cms().ArticleList(ctx, mapCmsArticleListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCmsArticleListOutput(output), nil
}

func (c *cCms) ArticleEdit(ctx context.Context, req *v1.CmsArticleEditReq) (res *v1.CmsArticleEditRes, err error) {
	err = contentservice.Cms().ArticleEdit(ctx, mapCmsArticleEditInput(req))
	return &v1.CmsArticleEditRes{}, err
}

func (c *cCms) ArticleDelete(ctx context.Context, req *v1.CmsArticleDeleteReq) (res *v1.CmsArticleDeleteRes, err error) {
	err = contentservice.Cms().ArticleDelete(ctx, req.Ids)
	return &v1.CmsArticleDeleteRes{}, err
}

func (c *cCms) ArticleStatus(ctx context.Context, req *v1.CmsArticleStatusReq) (res *v1.CmsArticleStatusRes, err error) {
	err = contentservice.Cms().ArticleStatus(ctx, req.Ids, req.Status)
	return &v1.CmsArticleStatusRes{}, err
}
