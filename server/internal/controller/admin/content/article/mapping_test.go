package article

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	articlev1 "vogo/api/admin/content/article/v1"
	"vogo/internal/model"
)

func TestCmsMappingPreservesPublicContract(t *testing.T) {
	input := mapCmsArticleListInput(&articlev1.GetListReq{
		Page: 2, PageSize: 30, Keyword: "release", Status: 1,
	})
	if input.Page != 2 || input.PageSize != 30 || input.Keyword != "release" || input.Status != 1 {
		t.Fatalf("article list input mapping lost fields: %+v", input)
	}

	// 数据库按会话时区返回时间，接口统一转成 UTC 的 RFC 3339。
	published := gtime.NewFromTime(time.Date(2026, 8, 30, 8, 0, 0, 0, time.FixedZone("", 8*3600)))
	response := mapCmsArticleListOutput(&model.CmsArticleListOutput{Items: []model.CmsArticleItem{{
		AuditInfo: model.AuditInfo{CreatedAt: published},
		Id:        9, Title: "Release", Slug: "release",
		Summary: "summary", Content: "content", Cover: "cover.png", Type: "news", Status: 1,
		Sort: 3, SeoTitle: "SEO", SeoKeywords: "key", SeoDescription: "description",
		PublishedAt: published,
	}}, Total: 1})
	if response.Total != 1 || len(response.Items) != 1 {
		t.Fatalf("unexpected article response: %+v", response)
	}
	item := response.Items[0]
	if item.Id != 9 || item.SeoDescription != "description" || item.PublishedAt != "2026-08-30T00:00:00Z" || item.CreatedAt != "2026-08-30T00:00:00Z" {
		t.Fatalf("article output mapping lost fields: %+v", item)
	}
}
