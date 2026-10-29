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

func mapPortalHomeInput(req *v1.PortalHomeReq) *model.CmsPortalHomeInput {
	return &model.CmsPortalHomeInput{TenantId: req.TenantId, Host: req.Host}
}

func mapPortalHomeOutput(output *model.CmsPortalHomeOutput) *v1.PortalHomeRes {
	page := mapCmsPageItems([]model.CmsPageItem{output.Page})[0]
	return &v1.PortalHomeRes{Site: *mapTenantPublicConfigOutput(&output.Site), Page: page, Blocks: mapCmsBlockItems(output.Blocks), Articles: mapCmsArticleItems(output.Articles)}
}

func mapPortalArticleListInput(req *v1.PortalArticleListReq) *model.CmsPortalArticleListInput {
	return &model.CmsPortalArticleListInput{TenantId: req.TenantId, Host: req.Host, Page: req.Page, PageSize: req.PageSize, Type: req.Type, Keyword: req.Keyword}
}

func mapPortalArticleListOutput(output *model.CmsArticleListOutput) *v1.PortalArticleListRes {
	return &v1.PortalArticleListRes{Items: mapCmsArticleItems(output.Items), Total: output.Total}
}

func mapPortalArticleDetailInput(req *v1.PortalArticleDetailReq) *model.CmsPortalArticleDetailInput {
	return &model.CmsPortalArticleDetailInput{TenantId: req.TenantId, Host: req.Host, Id: req.Id, Slug: req.Slug}
}

func mapPortalArticleDetailOutput(output *model.CmsArticleItem) *v1.PortalArticleDetailRes {
	items := mapCmsArticleItems([]model.CmsArticleItem{*output})
	return &v1.PortalArticleDetailRes{Item: items[0]}
}

func mapCmsArticleItems(items []model.CmsArticleItem) []v1.CmsArticleItem {
	result := make([]v1.CmsArticleItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsArticleItem{
			AuditInfo: mapAuditInfo(item.AuditInfo),
			Id:        item.Id, Title: item.Title, Slug: item.Slug, Summary: item.Summary, Content: item.Content,
			Cover: item.Cover, Type: item.Type, Status: item.Status, Sort: item.Sort,
			SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription,
			PublishedAt: item.PublishedAt,
		})
	}
	return result
}

func mapCmsPageItems(items []model.CmsPageItem) []v1.CmsPageItem {
	result := make([]v1.CmsPageItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsPageItem{
			AuditInfo: mapAuditInfo(item.AuditInfo),
			Id:        item.Id, Title: item.Title, Slug: item.Slug, Status: item.Status, Sort: item.Sort,
			SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription,
			Remark: item.Remark,
		})
	}
	return result
}

func mapCmsBlockItems(items []model.CmsBlockItem) []v1.CmsBlockItem {
	result := make([]v1.CmsBlockItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsBlockItem{
			AuditInfo: mapAuditInfo(item.AuditInfo),
			Id:        item.Id, PageSlug: item.PageSlug, Code: item.Code, Title: item.Title,
			Subtitle: item.Subtitle, Content: item.Content, Image: item.Image, LinkUrl: item.LinkUrl,
			Extra: item.Extra, Status: item.Status, Sort: item.Sort,
		})
	}
	return result
}

func mapAuditInfo(info model.AuditInfo) v1.AuditInfo {
	return v1.AuditInfo{CreatedBy: info.CreatedBy, CreatedByName: info.CreatedByName, CreatedAt: info.CreatedAt, UpdatedBy: info.UpdatedBy, UpdatedByName: info.UpdatedByName, UpdatedAt: info.UpdatedAt}
}
