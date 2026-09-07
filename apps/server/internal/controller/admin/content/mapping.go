package content

import (
	v1 "vogo/api/admin/content"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility"
)

func mapCmsCategoryListInput(req *v1.CmsCategoryListReq) *model.CmsCategoryListInput {
	return &model.CmsCategoryListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Type: req.Type, Status: req.Status}
}

func mapCmsCategoryItems(items []model.CmsCategoryItem) []v1.CmsCategoryItem {
	result := make([]v1.CmsCategoryItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsCategoryItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, Slug: item.Slug, Type: item.Type, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return result
}

func mapCmsCategoryListOutput(output *model.CmsCategoryListOutput) *v1.CmsCategoryListRes {
	return &v1.CmsCategoryListRes{Items: mapCmsCategoryItems(output.Items), Total: output.Total}
}

func mapCmsCategoryEditInput(req *v1.CmsCategoryEditReq) *model.CmsCategoryEditInput {
	return &model.CmsCategoryEditInput{Id: req.Id, Pid: req.Pid, Name: req.Name, Slug: req.Slug, Type: req.Type, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapCmsArticleListInput(req *v1.CmsArticleListReq) *model.CmsArticleListInput {
	return &model.CmsArticleListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, CategoryId: req.CategoryId, Type: req.Type, Status: req.Status}
}

func mapCmsArticleItems(items []model.CmsArticleItem) []v1.CmsArticleItem {
	result := make([]v1.CmsArticleItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsArticleItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, CategoryId: item.CategoryId, CategoryName: item.CategoryName,
			Title: item.Title, Slug: item.Slug, Summary: item.Summary, Content: item.Content,
			Cover: item.Cover, Type: item.Type, Status: item.Status, Sort: item.Sort,
			SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription,
			PublishedAt: item.PublishedAt,
		})
	}
	return result
}

func mapCmsArticleListOutput(output *model.CmsArticleListOutput) *v1.CmsArticleListRes {
	return &v1.CmsArticleListRes{Items: mapCmsArticleItems(output.Items), Total: output.Total}
}

func mapCmsArticleEditInput(req *v1.CmsArticleEditReq) *model.CmsArticleEditInput {
	return &model.CmsArticleEditInput{
		Id: req.Id, CategoryId: req.CategoryId, Title: req.Title, Slug: req.Slug,
		Summary: req.Summary, Content: req.Content, Cover: req.Cover, Type: req.Type,
		Status: req.Status, Sort: req.Sort, SeoTitle: req.SeoTitle,
		SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription,
	}
}

func mapCmsPageListInput(req *v1.CmsPageListReq) *model.CmsPageListInput {
	return &model.CmsPageListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status}
}

func mapCmsPageItems(items []model.CmsPageItem) []v1.CmsPageItem {
	result := make([]v1.CmsPageItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsPageItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, Title: item.Title, Slug: item.Slug, Status: item.Status, Sort: item.Sort,
			SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription,
			Remark: item.Remark,
		})
	}
	return result
}

func mapCmsPageListOutput(output *model.CmsPageListOutput) *v1.CmsPageListRes {
	return &v1.CmsPageListRes{Items: mapCmsPageItems(output.Items), Total: output.Total}
}

func mapCmsPageEditInput(req *v1.CmsPageEditReq) *model.CmsPageEditInput {
	return &model.CmsPageEditInput{
		Id: req.Id, Title: req.Title, Slug: req.Slug, Status: req.Status, Sort: req.Sort,
		SeoTitle: req.SeoTitle, SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription,
		Remark: req.Remark,
	}
}

func mapCmsBlockListInput(req *v1.CmsBlockListReq) *model.CmsBlockListInput {
	return &model.CmsBlockListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, PageSlug: req.PageSlug, Keyword: req.Keyword, Status: req.Status}
}

func mapCmsBlockItems(items []model.CmsBlockItem) []v1.CmsBlockItem {
	result := make([]v1.CmsBlockItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsBlockItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, PageSlug: item.PageSlug, Code: item.Code, Title: item.Title,
			Subtitle: item.Subtitle, Content: item.Content, Image: item.Image, LinkUrl: item.LinkUrl,
			Extra: item.Extra, Status: item.Status, Sort: item.Sort,
		})
	}
	return result
}

func mapCmsBlockListOutput(output *model.CmsBlockListOutput) *v1.CmsBlockListRes {
	return &v1.CmsBlockListRes{Items: mapCmsBlockItems(output.Items), Total: output.Total}
}

func mapCmsBlockEditInput(req *v1.CmsBlockEditReq) *model.CmsBlockEditInput {
	return &model.CmsBlockEditInput{
		Id: req.Id, PageSlug: req.PageSlug, Code: req.Code, Title: req.Title,
		Subtitle: req.Subtitle, Content: req.Content, Image: req.Image, LinkUrl: req.LinkUrl,
		Extra: req.Extra, Status: req.Status, Sort: req.Sort,
	}
}

func mapTenantPublicConfigInput(tenantId, host string) *model.TenantPublicConfigInput {
	return &model.TenantPublicConfigInput{TenantId: tenantId, Host: host}
}

func mapTenantPublicConfigOutput(output *model.TenantPublicConfigOutput) *v1.PortalSiteConfigRes {
	return &v1.PortalSiteConfigRes{
		TenantId: output.TenantId, Name: output.Name, SystemName: output.SystemName,
		Domain: output.Domain, Logo: output.Logo, Theme: output.Theme,
		AdminEntryEnabled: output.AdminEntryEnabled, DefaultHomePath: output.DefaultHomePath,
		RememberAccountEnabled: output.RememberAccountEnabled, MaintenanceEnabled: output.MaintenanceEnabled,
		MaintenanceMessage: output.MaintenanceMessage,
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

func mapPortalMemberRegisterInput(req *v1.PortalMemberRegisterReq, host string) *model.MemberPortalRegisterInput {
	return &model.MemberPortalRegisterInput{
		TenantId: req.TenantId, Host: host, Username: req.Username, Password: req.Password, Phone: req.Phone,
		Email: req.Email, Nickname: req.Nickname, RealName: req.RealName, Birthday: req.Birthday,
	}
}

func mapPortalMemberLoginInput(req *v1.PortalMemberLoginReq, host string) *model.MemberPortalLoginInput {
	return &model.MemberPortalLoginInput{TenantId: req.TenantId, Host: host, Username: req.Username, Password: req.Password}
}

func mapPortalMemberLoginOutput(output *model.MemberPortalLoginOutput) *v1.PortalMemberLoginRes {
	return &v1.PortalMemberLoginRes{
		AccessToken: output.AccessToken, TenantId: output.TenantId, MemberId: output.MemberId,
		UserId: output.UserId, Username: output.Username, Nickname: output.Nickname,
	}
}

func mapPortalMemberProfileInput(claims *utility.MemberJwtClaims) *model.MemberPortalProfileInput {
	if claims == nil {
		return nil
	}
	return &model.MemberPortalProfileInput{
		TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username,
		SessionId: claims.SessionId, SessionVersion: claims.SessionVersion,
	}
}

func mapPortalMemberProfileOutput(output *model.MemberPortalProfileOutput) *v1.PortalMemberProfileRes {
	return &v1.PortalMemberProfileRes{
		Id: output.Id, TenantId: output.TenantId, UserId: output.UserId, Username: output.Username,
		Phone: output.Phone, Email: output.Email, Nickname: output.Nickname, RealName: output.RealName,
		AvatarAttachmentId: output.AvatarAttachmentId, AvatarUrl: output.AvatarUrl,
		Gender: output.Gender, Birthday: output.Birthday, LevelId: output.LevelId, GroupId: output.GroupId,
		Points: output.Points, Balance: output.Balance, Status: output.Status, RegisterAt: output.RegisterAt, RegisterIp: output.RegisterIp,
	}
}
