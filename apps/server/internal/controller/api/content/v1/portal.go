package v1

import (
	"context"

	"vogo/api/api/content/v1"
	"vogo/internal/model"
	contentservice "vogo/internal/service/content"
)

var Portal = cPortal{}

type cPortal struct{}

func (c *cPortal) SiteConfig(ctx context.Context, req *v1.PortalSiteConfigReq) (res *v1.PortalSiteConfigRes, err error) {
	output, err := contentservice.Cms().PortalSiteConfig(ctx, mapTenantPublicConfigInput(req.TenantId, req.Host))
	if err != nil {
		return nil, err
	}
	return mapTenantPublicConfigOutput(output), nil
}

func (c *cPortal) Legal(ctx context.Context, req *v1.PortalLegalReq) (res *v1.PortalLegalRes, err error) {
	output, err := contentservice.Cms().PortalLegal(ctx, &model.PortalLegalInput{TenantId: req.TenantId, Host: req.Host, Kind: req.Kind})
	if err != nil {
		return nil, err
	}
	return mapPortalLegalOutput(output), nil
}

func (c *cPortal) LegalVersions(ctx context.Context, req *v1.PortalLegalVersionsReq) (res *v1.PortalLegalVersionsRes, err error) {
	output, err := contentservice.Cms().PortalLegalVersions(ctx, mapTenantPublicConfigInput(req.TenantId, req.Host))
	if err != nil {
		return nil, err
	}
	return &v1.PortalLegalVersionsRes{TermsVersion: output.TermsVersion, PrivacyVersion: output.PrivacyVersion}, nil
}

func (c *cPortal) Home(ctx context.Context, req *v1.PortalHomeReq) (res *v1.PortalHomeRes, err error) {
	output, err := contentservice.Cms().PortalHome(ctx, mapPortalHomeInput(req))
	if err != nil {
		return nil, err
	}
	return mapPortalHomeOutput(output), nil
}

func (c *cPortal) ArticleList(ctx context.Context, req *v1.PortalArticleListReq) (res *v1.PortalArticleListRes, err error) {
	output, err := contentservice.Cms().PortalArticleList(ctx, mapPortalArticleListInput(req))
	if err != nil {
		return nil, err
	}
	return mapPortalArticleListOutput(output), nil
}

func (c *cPortal) ArticleDetail(ctx context.Context, req *v1.PortalArticleDetailReq) (res *v1.PortalArticleDetailRes, err error) {
	output, err := contentservice.Cms().PortalArticleDetail(ctx, mapPortalArticleDetailInput(req))
	if err != nil {
		return nil, err
	}
	return mapPortalArticleDetailOutput(output), nil
}
