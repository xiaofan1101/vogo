package content

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/content"
	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/service"
	"vogo/utility"
)

var Portal = cPortal{}

type cPortal struct{}

func (c *cPortal) SiteConfig(ctx context.Context, req *v1.PortalSiteConfigReq) (res *v1.PortalSiteConfigRes, err error) {
	output, err := service.Cms().PortalSiteConfig(ctx, mapTenantPublicConfigInput(req.TenantId, req.Host))
	if err != nil {
		return nil, err
	}
	return mapTenantPublicConfigOutput(output), nil
}

func (c *cPortal) Home(ctx context.Context, req *v1.PortalHomeReq) (res *v1.PortalHomeRes, err error) {
	output, err := service.Cms().PortalHome(ctx, mapPortalHomeInput(req))
	if err != nil {
		return nil, err
	}
	return mapPortalHomeOutput(output), nil
}

func (c *cPortal) ArticleList(ctx context.Context, req *v1.PortalArticleListReq) (res *v1.PortalArticleListRes, err error) {
	output, err := service.Cms().PortalArticleList(ctx, mapPortalArticleListInput(req))
	if err != nil {
		return nil, err
	}
	return mapPortalArticleListOutput(output), nil
}

func (c *cPortal) ArticleDetail(ctx context.Context, req *v1.PortalArticleDetailReq) (res *v1.PortalArticleDetailRes, err error) {
	output, err := service.Cms().PortalArticleDetail(ctx, mapPortalArticleDetailInput(req))
	if err != nil {
		return nil, err
	}
	return mapPortalArticleDetailOutput(output), nil
}

func (c *cPortal) MemberRegister(ctx context.Context, req *v1.PortalMemberRegisterReq) (res *v1.PortalMemberRegisterRes, err error) {
	err = service.Member().PortalRegister(ctx, mapPortalMemberRegisterInput(req, bizctx.Host(ctx)))
	return &v1.PortalMemberRegisterRes{}, err
}

func (c *cPortal) MemberLogin(ctx context.Context, req *v1.PortalMemberLoginReq) (res *v1.PortalMemberLoginRes, err error) {
	output, err := service.Member().PortalLogin(ctx, mapPortalMemberLoginInput(req, bizctx.Host(ctx)))
	if err != nil {
		return nil, err
	}
	return mapPortalMemberLoginOutput(output), nil
}

func (c *cPortal) MemberProfile(ctx context.Context, req *v1.PortalMemberProfileReq) (res *v1.PortalMemberProfileRes, err error) {
	token := portalBearerToken(ctx)
	if token == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "未登录")
	}
	claims, err := utility.ParseMemberAccessToken(ctx, token)
	if err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "未登录")
	}
	output, err := service.Member().PortalProfile(ctx, mapPortalMemberProfileInput(claims))
	if err != nil {
		return nil, err
	}
	return mapPortalMemberProfileOutput(output), nil
}

func portalBearerToken(ctx context.Context) string {
	r := ghttp.RequestFromCtx(ctx)
	if r == nil {
		return ""
	}
	parts := strings.Fields(r.GetHeader("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}
