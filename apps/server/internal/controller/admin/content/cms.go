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

func (c *cCms) PageList(ctx context.Context, req *v1.CmsPageListReq) (res *v1.CmsPageListRes, err error) {
	output, err := contentservice.Cms().PageList(ctx, mapCmsPageListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCmsPageListOutput(output), nil
}

func (c *cCms) PageEdit(ctx context.Context, req *v1.CmsPageEditReq) (res *v1.CmsPageEditRes, err error) {
	err = contentservice.Cms().PageEdit(ctx, mapCmsPageEditInput(req))
	return &v1.CmsPageEditRes{}, err
}

func (c *cCms) PageDelete(ctx context.Context, req *v1.CmsPageDeleteReq) (res *v1.CmsPageDeleteRes, err error) {
	err = contentservice.Cms().PageDelete(ctx, req.Ids)
	return &v1.CmsPageDeleteRes{}, err
}

func (c *cCms) PageStatus(ctx context.Context, req *v1.CmsPageStatusReq) (res *v1.CmsPageStatusRes, err error) {
	err = contentservice.Cms().PageStatus(ctx, req.Ids, req.Status)
	return &v1.CmsPageStatusRes{}, err
}

func (c *cCms) BlockList(ctx context.Context, req *v1.CmsBlockListReq) (res *v1.CmsBlockListRes, err error) {
	output, err := contentservice.Cms().BlockList(ctx, mapCmsBlockListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCmsBlockListOutput(output), nil
}

func (c *cCms) BlockEdit(ctx context.Context, req *v1.CmsBlockEditReq) (res *v1.CmsBlockEditRes, err error) {
	err = contentservice.Cms().BlockEdit(ctx, mapCmsBlockEditInput(req))
	return &v1.CmsBlockEditRes{}, err
}

func (c *cCms) BlockDelete(ctx context.Context, req *v1.CmsBlockDeleteReq) (res *v1.CmsBlockDeleteRes, err error) {
	err = contentservice.Cms().BlockDelete(ctx, req.Ids)
	return &v1.CmsBlockDeleteRes{}, err
}

func (c *cCms) BlockStatus(ctx context.Context, req *v1.CmsBlockStatusReq) (res *v1.CmsBlockStatusRes, err error) {
	err = contentservice.Cms().BlockStatus(ctx, req.Ids, req.Status)
	return &v1.CmsBlockStatusRes{}, err
}
