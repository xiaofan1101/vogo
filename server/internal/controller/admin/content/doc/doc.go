package doc

import (
	docv1 "vogo/api/admin/content/doc/v1"
	admincontentctrl "vogo/internal/controller/admin/content"
	"vogo/internal/model"
)

func mapCmsDocumentItems(items []model.CmsArticleItem) []docv1.Item {
	result := make([]docv1.Item, 0, len(items))
	for _, item := range items {
		result = append(result, docv1.Item{
			CmsArticleItem: admincontentctrl.MapCmsArticleItem(item), CategoryId: item.CategoryId, CategoryName: item.CategoryName,
		})
	}
	return result
}
