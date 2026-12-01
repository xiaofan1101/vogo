package content

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

// 文档的摘要和 SEO 字段按表列宽限长（summary 500、seo_keywords 255、seo_description 500）：上限比列宽大时，
// 超长输入通过校验后由数据库报错。
func TestDocumentSaveBoundsMatchColumnWidths(t *testing.T) {
	ctx := context.Background()
	valid := CmsDocumentSaveReq{CategoryId: 1, Title: "t", Summary: strings.Repeat("s", 500), SeoKeywords: strings.Repeat("k", 255), SeoDescription: strings.Repeat("d", 500)}
	if err := g.Validator().Data(valid).Run(ctx); err != nil {
		t.Fatalf("document at every column width rejected: %v", err)
	}
	for name, req := range map[string]CmsDocumentSaveReq{
		"summary":        {CategoryId: 1, Title: "t", Summary: strings.Repeat("s", 501)},
		"seoKeywords":    {CategoryId: 1, Title: "t", SeoKeywords: strings.Repeat("k", 256)},
		"seoDescription": {CategoryId: 1, Title: "t", SeoDescription: strings.Repeat("d", 501)},
	} {
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("%s beyond its column width accepted", name)
		}
	}
}
