package docs

import (
	docsv1 "vogo/api/api/docs/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapCategories(items []model.CmsDocumentCategoryItem) []docsv1.DocumentCategoryItem {
	result := make([]docsv1.DocumentCategoryItem, 0, len(items))
	for _, item := range items {
		result = append(result, docsv1.DocumentCategoryItem{
			Id: item.Id, Pid: item.Pid, Name: item.Name, Slug: item.Slug, Sort: item.Sort,
			DocumentCount: item.DocumentCount, HasChildren: item.HasChildren,
		})
	}
	return result
}

func mapDocumentSummaries(items []model.CmsArticleItem) []docsv1.DocumentSummaryItem {
	result := make([]docsv1.DocumentSummaryItem, 0, len(items))
	for _, item := range items {
		result = append(result, docsv1.DocumentSummaryItem{
			Id: item.Id, CategoryId: item.CategoryId, Title: item.Title, Slug: item.Slug, Summary: item.Summary,
		})
	}
	return result
}

func mapDocuments(items []model.CmsArticleItem) []docsv1.DocumentItem {
	result := make([]docsv1.DocumentItem, 0, len(items))
	for _, item := range items {
		result = append(result, docsv1.DocumentItem{
			Id: item.Id, CategoryId: item.CategoryId, CategoryName: item.CategoryName,
			Title: item.Title, Slug: item.Slug, Summary: item.Summary, Content: item.Content,
			Sort: item.Sort, SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords,
			SeoDescription: item.SeoDescription, PublishedAt: viewtime.Format(item.PublishedAt),
		})
	}
	return result
}
