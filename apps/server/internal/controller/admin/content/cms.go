package content

import (
	"context"

	v1 "vogo/api/admin/content"
	"vogo/internal/service"
)

var Cms = cCms{}

type cCms struct{}

func (c *cCms) CategoryList(ctx context.Context, req *v1.CmsCategoryListReq) (res *v1.CmsCategoryListRes, err error) {
	return service.Cms().CategoryList(ctx, req)
}

func (c *cCms) CategoryEdit(ctx context.Context, req *v1.CmsCategoryEditReq) (res *v1.CmsCategoryEditRes, err error) {
	err = service.Cms().CategoryEdit(ctx, req)
	return &v1.CmsCategoryEditRes{}, err
}

func (c *cCms) CategoryDelete(ctx context.Context, req *v1.CmsCategoryDeleteReq) (res *v1.CmsCategoryDeleteRes, err error) {
	err = service.Cms().CategoryDelete(ctx, req.Ids)
	return &v1.CmsCategoryDeleteRes{}, err
}

func (c *cCms) ArticleList(ctx context.Context, req *v1.CmsArticleListReq) (res *v1.CmsArticleListRes, err error) {
	return service.Cms().ArticleList(ctx, req)
}

func (c *cCms) ArticleEdit(ctx context.Context, req *v1.CmsArticleEditReq) (res *v1.CmsArticleEditRes, err error) {
	err = service.Cms().ArticleEdit(ctx, req)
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

func (c *cCms) BlockList(ctx context.Context, req *v1.CmsBlockListReq) (res *v1.CmsBlockListRes, err error) {
	return service.Cms().BlockList(ctx, req)
}

func (c *cCms) BlockEdit(ctx context.Context, req *v1.CmsBlockEditReq) (res *v1.CmsBlockEditRes, err error) {
	err = service.Cms().BlockEdit(ctx, req)
	return &v1.CmsBlockEditRes{}, err
}

func (c *cCms) BlockDelete(ctx context.Context, req *v1.CmsBlockDeleteReq) (res *v1.CmsBlockDeleteRes, err error) {
	err = service.Cms().BlockDelete(ctx, req.Ids)
	return &v1.CmsBlockDeleteRes{}, err
}
