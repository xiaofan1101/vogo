package doc

import (
	"testing"

	"vogo/internal/model"
)

func TestCmsDocumentMappingKeepsCategory(t *testing.T) {
	items := mapCmsDocumentItems([]model.CmsArticleItem{{
		Id: 9, CategoryId: 8, CategoryName: "指南", Title: "快速开始", SeoDescription: "description",
	}})
	if len(items) != 1 {
		t.Fatalf("unexpected document items: %+v", items)
	}
	item := items[0]
	if item.Id != 9 || item.CategoryId != 8 || item.CategoryName != "指南" || item.Title != "快速开始" || item.SeoDescription != "description" {
		t.Fatalf("document output mapping lost fields: %+v", item)
	}
}
