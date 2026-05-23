package content

import (
	"context"

	v1 "vogo/api/admin/content"
	"vogo/internal/service"
)

var Portal = cPortal{}

type cPortal struct{}

func (c *cPortal) SiteConfig(ctx context.Context, req *v1.PortalSiteConfigReq) (res *v1.PortalSiteConfigRes, err error) {
	return service.Cms().PortalSiteConfig(ctx, req)
}

func (c *cPortal) Home(ctx context.Context, req *v1.PortalHomeReq) (res *v1.PortalHomeRes, err error) {
	return service.Cms().PortalHome(ctx, req)
}

func (c *cPortal) ArticleList(ctx context.Context, req *v1.PortalArticleListReq) (res *v1.PortalArticleListRes, err error) {
	return service.Cms().PortalArticleList(ctx, req)
}

func (c *cPortal) ArticleDetail(ctx context.Context, req *v1.PortalArticleDetailReq) (res *v1.PortalArticleDetailRes, err error) {
	return service.Cms().PortalArticleDetail(ctx, req)
}

func (c *cPortal) MemberRegister(ctx context.Context, req *v1.PortalMemberRegisterReq) (res *v1.PortalMemberRegisterRes, err error) {
	err = service.Member().PortalRegister(ctx, req)
	return &v1.PortalMemberRegisterRes{}, err
}

func (c *cPortal) MemberLogin(ctx context.Context, req *v1.PortalMemberLoginReq) (res *v1.PortalMemberLoginRes, err error) {
	return service.Member().PortalLogin(ctx, req)
}

func (c *cPortal) MemberProfile(ctx context.Context, req *v1.PortalMemberProfileReq) (res *v1.PortalMemberProfileRes, err error) {
	return service.Member().PortalProfile(ctx)
}
