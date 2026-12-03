package v1

import (
	v1 "vogo/api/api/content/v1"
	"vogo/internal/model"
)

func mapTenantPublicConfigInput(tenantId, host string) *model.TenantPublicConfigInput {
	return &model.TenantPublicConfigInput{TenantId: tenantId, Host: host}
}

func mapTenantPublicConfigOutput(output *model.TenantPublicConfigOutput) *v1.PortalSiteConfigRes {
	return &v1.PortalSiteConfigRes{
		TenantId: output.TenantId, Name: output.Name, SystemName: output.SystemName,
		Domain: output.Domain, Logo: output.Logo, Favicon: output.Favicon, PrimaryColor: output.PrimaryColor,
		CopyrightOwner: output.CopyrightOwner, ICP: output.ICP, ServicePhone: output.ServicePhone, ServiceEmail: output.ServiceEmail,
		AdminEntryEnabled: output.AdminEntryEnabled, DefaultHomePath: output.DefaultHomePath,
		RememberAccountEnabled: output.RememberAccountEnabled, MaintenanceEnabled: output.MaintenanceEnabled,
		MaintenanceMessage: output.MaintenanceMessage, Template: output.Template,
	}
}

func mapPortalLegalOutput(output *model.PortalLegalOutput) *v1.PortalLegalRes {
	return &v1.PortalLegalRes{Kind: output.Kind, Title: output.Title, Content: output.Content, Version: output.Version}
}

func mapPortalHomeInput(req *v1.PortalHomeReq) *model.CmsPortalHomeInput {
	return &model.CmsPortalHomeInput{TenantId: req.TenantId, Host: req.Host}
}

func mapPortalHomeOutput(output *model.CmsPortalHomeOutput) *v1.PortalHomeRes {
	return &v1.PortalHomeRes{Site: *mapTenantPublicConfigOutput(&output.Site), Page: mapCmsPageItem(output.Page), Blocks: mapCmsBlockItems(output.Blocks), Articles: mapCmsArticleSummaryItems(output.Articles)}
}

func mapPortalArticleListInput(req *v1.PortalArticleListReq) *model.CmsPortalArticleListInput {
	return &model.CmsPortalArticleListInput{TenantId: req.TenantId, Host: req.Host, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword}
}

func mapPortalArticleListOutput(output *model.CmsArticleListOutput) *v1.PortalArticleListRes {
	return &v1.PortalArticleListRes{Items: mapCmsArticleSummaryItems(output.Items), Total: output.Total}
}

func mapPortalArticleDetailInput(req *v1.PortalArticleDetailReq) *model.CmsPortalArticleDetailInput {
	return &model.CmsPortalArticleDetailInput{TenantId: req.TenantId, Host: req.Host, Id: req.Id, Slug: req.Slug}
}

func mapPortalArticleDetailOutput(output *model.CmsArticleItem) *v1.PortalArticleDetailRes {
	return &v1.PortalArticleDetailRes{Item: v1.CmsArticleItem{CmsArticleSummaryItem: mapCmsArticleSummaryItem(*output), Content: output.Content}}
}

func mapCmsArticleSummaryItems(items []model.CmsArticleItem) []v1.CmsArticleSummaryItem {
	result := make([]v1.CmsArticleSummaryItem, 0, len(items))
	for _, item := range items {
		result = append(result, mapCmsArticleSummaryItem(item))
	}
	return result
}

func mapCmsArticleSummaryItem(item model.CmsArticleItem) v1.CmsArticleSummaryItem {
	return v1.CmsArticleSummaryItem{
		Id: item.Id, Title: item.Title, Slug: item.Slug, Summary: item.Summary, Cover: item.Cover,
		SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription, PublishedAt: item.PublishedAt,
	}
}

func mapCmsPageItem(item model.CmsPageItem) v1.CmsPageItem {
	return v1.CmsPageItem{
		Id: item.Id, Title: item.Title, Slug: item.Slug,
		SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription,
	}
}

func mapCmsBlockItems(items []model.CmsBlockItem) []v1.CmsBlockItem {
	result := make([]v1.CmsBlockItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsBlockItem{
			Id: item.Id, PageSlug: item.PageSlug, Code: item.Code, Title: item.Title,
			Subtitle: item.Subtitle, Content: item.Content, Image: item.Image, LinkUrl: item.LinkUrl, Extra: item.Extra,
		})
	}
	return result
}
