package content

import (
	"context"

	v1 "vogo/api/admin/content"
	"vogo/internal/model"
	contentservice "vogo/internal/service/content"
)

func (c *cCms) SiteGet(ctx context.Context, req *v1.CmsSiteGetReq) (res *v1.CmsSiteGetRes, err error) {
	output, err := contentservice.Cms().SiteGet(ctx)
	if err != nil {
		return nil, err
	}
	return mapCmsSiteOutput(output), nil
}

func (c *cCms) SiteAppearance(ctx context.Context, req *v1.CmsSiteAppearanceReq) (res *v1.CmsSiteAppearanceRes, err error) {
	err = contentservice.Cms().SiteAppearanceSave(ctx, &model.CmsSiteAppearanceInput{Template: req.Template, BrandColor: req.BrandColor})
	return &v1.CmsSiteAppearanceRes{}, err
}

func (c *cCms) SiteSeo(ctx context.Context, req *v1.CmsSiteSeoReq) (res *v1.CmsSiteSeoRes, err error) {
	err = contentservice.Cms().SiteSeoSave(ctx, &model.CmsSiteSeoInput{SeoTitle: req.SeoTitle, SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription})
	return &v1.CmsSiteSeoRes{}, err
}

func (c *cCms) SiteSection(ctx context.Context, req *v1.CmsSiteSectionReq) (res *v1.CmsSiteSectionRes, err error) {
	err = contentservice.Cms().SiteSectionSave(ctx, &model.CmsSiteSectionInput{
		Code: req.Code, Title: req.Title, Subtitle: req.Subtitle, Content: req.Content,
		Image: req.Image, LinkUrl: req.LinkUrl, Extra: req.Extra, Status: req.Status,
	})
	return &v1.CmsSiteSectionRes{}, err
}

func mapCmsSiteOutput(output *model.CmsSiteOutput) *v1.CmsSiteGetRes {
	sections := make([]v1.CmsSiteSection, 0, len(output.Sections))
	for _, item := range output.Sections {
		sections = append(sections, v1.CmsSiteSection{
			Code: item.Code, Title: item.Title, Subtitle: item.Subtitle, Content: item.Content, Image: item.Image,
			LinkUrl: item.LinkUrl, Extra: item.Extra, Status: item.Status, Configured: item.Configured, Visible: item.Visible,
		})
	}
	return &v1.CmsSiteGetRes{
		Template: output.Template, BrandColor: output.BrandColor, Sections: sections,
		Seo: v1.CmsSiteSeo{SeoTitle: output.Seo.SeoTitle, SeoKeywords: output.Seo.SeoKeywords, SeoDescription: output.Seo.SeoDescription},
	}
}
