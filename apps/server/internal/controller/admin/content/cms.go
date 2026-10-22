package content

import (
	"context"

	v1 "vogo/api/admin/content"
	contentservice "vogo/internal/service/content"
)

var Cms = cCms{}

type cCms struct{}

func (c *cCms) CategoryList(ctx context.Context, req *v1.CmsCategoryListReq) (res *v1.CmsCategoryListRes, err error) {
	output, err := contentservice.Cms().CategoryList(ctx, mapCmsCategoryListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCmsCategoryListOutput(output), nil
}

func (c *cCms) CategoryEdit(ctx context.Context, req *v1.CmsCategoryEditReq) (res *v1.CmsCategoryEditRes, err error) {
	err = contentservice.Cms().CategoryEdit(ctx, mapCmsCategoryEditInput(req))
	return &v1.CmsCategoryEditRes{}, err
}

func (c *cCms) CategoryDelete(ctx context.Context, req *v1.CmsCategoryDeleteReq) (res *v1.CmsCategoryDeleteRes, err error) {
	err = contentservice.Cms().CategoryDelete(ctx, req.Ids)
	return &v1.CmsCategoryDeleteRes{}, err
}

func (c *cCms) CategoryStatus(ctx context.Context, req *v1.CmsCategoryStatusReq) (res *v1.CmsCategoryStatusRes, err error) {
	err = contentservice.Cms().CategoryStatus(ctx, req.Ids, req.Status)
	return &v1.CmsCategoryStatusRes{}, err
}

func (c *cCms) ArticleList(ctx context.Context, req *v1.CmsArticleListReq) (res *v1.CmsArticleListRes, err error) {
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
	err = contentservice.Cms().ArticleStatus(ctx, req.Id, req.Status)
	return &v1.CmsArticleStatusRes{}, err
}
