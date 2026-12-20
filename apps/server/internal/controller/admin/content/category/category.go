package category

import (
	categoryv1 "vogo/api/admin/content/category/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapCmsDocumentCategoryItems(items []model.CmsCategoryItem) []categoryv1.Item {
	result := make([]categoryv1.Item, 0, len(items))
	for _, item := range items {
		result = append(result, categoryv1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, Slug: item.Slug, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return result
}
