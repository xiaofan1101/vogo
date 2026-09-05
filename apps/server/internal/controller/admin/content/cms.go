package content

import (
	"context"

	v1 "vogo/api/admin/content"
	"vogo/internal/service"
)

var Cms = cCms{}

type cCms struct{}

func (c *cCms) CategoryList(ctx context.Context, req *v1.CmsCategoryListReq) (res *v1.CmsCategoryListRes, err error) {
	output, err := service.Cms().CategoryList(ctx, mapCmsCategoryListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCmsCategoryListOutput(output), nil
}

func (c *cCms) CategoryEdit(ctx context.Context, req *v1.CmsCategoryEditReq) (res *v1.CmsCategoryEditRes, err error) {
	err = service.Cms().CategoryEdit(ctx, mapCmsCategoryEditInput(req))
	return &v1.CmsCategoryEditRes{}, err
}

func (c *cCms) CategoryDelete(ctx context.Context, req *v1.CmsCategoryDeleteReq) (res *v1.CmsCategoryDeleteRes, err error) {
	err = service.Cms().CategoryDelete(ctx, req.Ids)
	return &v1.CmsCategoryDeleteRes{}, err
}

func (c *cCms) CategoryStatus(ctx context.Context, req *v1.CmsCategoryStatusReq) (res *v1.CmsCategoryStatusRes, err error) {
	err = service.Cms().CategoryStatus(ctx, req.Ids, req.Status)
	return &v1.CmsCategoryStatusRes{}, err
}

func (c *cCms) ArticleList(ctx context.Context, req *v1.CmsArticleListReq) (res *v1.CmsArticleListRes, err error) {
	output, err := service.Cms().ArticleList(ctx, mapCmsArticleListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCmsArticleListOutput(output), nil
}

func (c *cCms) ArticleEdit(ctx context.Context, req *v1.CmsArticleEditReq) (res *v1.CmsArticleEditRes, err error) {
	err = service.Cms().ArticleEdit(ctx, mapCmsArticleEditInput(req))
	return &v1.CmsArticleEditRes{}, err
}

func (c *cCms) ArticleDelete(ctx context.Context, req *v1.CmsArticleDeleteReq) (res *v1.CmsArticleDeleteRes, err error) {
	err = service.Cms().ArticleDelete(ctx, req.Ids)
	return &v1.CmsArticleDeleteRes{}, err
}

func (c *cCms) ArticleStatus(ctx context.Context, req *v1.CmsArticleStatusReq) (res *v1.CmsArticleStatusRes, err error) {
	err = service.Cms().ArticleStatus(ctx, req.Id, req.Status)
	return &v1.CmsArticleStatusRes{}, err
}

func (c *cCms) PageList(ctx context.Context, req *v1.CmsPageListReq) (res *v1.CmsPageListRes, err error) {
	output, err := service.Cms().PageList(ctx, mapCmsPageListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCmsPageListOutput(output), nil
}

func (c *cCms) PageEdit(ctx context.Context, req *v1.CmsPageEditReq) (res *v1.CmsPageEditRes, err error) {
	err = service.Cms().PageEdit(ctx, mapCmsPageEditInput(req))
	return &v1.CmsPageEditRes{}, err
}

func (c *cCms) PageDelete(ctx context.Context, req *v1.CmsPageDeleteReq) (res *v1.CmsPageDeleteRes, err error) {
	err = service.Cms().PageDelete(ctx, req.Ids)
	return &v1.CmsPageDeleteRes{}, err
}

func (c *cCms) PageStatus(ctx context.Context, req *v1.CmsPageStatusReq) (res *v1.CmsPageStatusRes, err error) {
	err = service.Cms().PageStatus(ctx, req.Ids, req.Status)
	return &v1.CmsPageStatusRes{}, err
}

func (c *cCms) BlockList(ctx context.Context, req *v1.CmsBlockListReq) (res *v1.CmsBlockListRes, err error) {
	output, err := service.Cms().BlockList(ctx, mapCmsBlockListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCmsBlockListOutput(output), nil
}

func (c *cCms) BlockEdit(ctx context.Context, req *v1.CmsBlockEditReq) (res *v1.CmsBlockEditRes, err error) {
	err = service.Cms().BlockEdit(ctx, mapCmsBlockEditInput(req))
	return &v1.CmsBlockEditRes{}, err
}

func (c *cCms) BlockDelete(ctx context.Context, req *v1.CmsBlockDeleteReq) (res *v1.CmsBlockDeleteRes, err error) {
	err = service.Cms().BlockDelete(ctx, req.Ids)
	return &v1.CmsBlockDeleteRes{}, err
}

func (c *cCms) BlockStatus(ctx context.Context, req *v1.CmsBlockStatusReq) (res *v1.CmsBlockStatusRes, err error) {
	err = service.Cms().BlockStatus(ctx, req.Ids, req.Status)
	return &v1.CmsBlockStatusRes{}, err
}
