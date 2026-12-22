package content

import (
	contentapi "vogo/api/admin/content"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func MapCmsArticleItem(item model.CmsArticleItem) contentapi.CmsArticleItem {
	return contentapi.CmsArticleItem{
		AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
		Id:        item.Id, Title: item.Title, Slug: item.Slug, Summary: item.Summary, Content: item.Content,
		Cover: item.Cover, Type: item.Type, Status: item.Status, Sort: item.Sort,
		SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription,
		PublishedAt: viewtime.Format(item.PublishedAt),
	}
}
