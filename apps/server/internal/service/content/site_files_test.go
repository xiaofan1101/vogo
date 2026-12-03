package content

import (
	"testing"
	"time"

	contentschema "vogo/internal/service/content/schema"
	systemconfig "vogo/internal/service/system/config"
)

// 内容地址与门户路由一致：文章在 /news/<别名>，文档在 /docs/<别名>；别名按单个路径段转义，不会多出路径层级。
func TestPortalContentPathMatchesPortalRoutes(t *testing.T) {
	for _, tc := range []struct{ contentType, slug, want string }{
		{contentschema.ArticleType, "release-5-7", "/news/release-5-7"},
		{contentschema.DocumentType, "getting-started", "/docs/getting-started"},
		{contentschema.ArticleType, "中文-标题", "/news/%E4%B8%AD%E6%96%87-%E6%A0%87%E9%A2%98"},
		{contentschema.ArticleType, "a/b?c#d", "/news/a%2Fb%3Fc%23d"},
	} {
		if got := portalContentPath(tc.contentType, tc.slug); got != tc.want {
			t.Errorf("portalContentPath(%q, %q) = %q, want %q", tc.contentType, tc.slug, got, tc.want)
		}
	}
}

// 固定页面：首页总在；文章列表和文档中心只在有公开内容时收录；两份协议的 lastmod 取协议版本，版本无法解析时不输出。
func TestPortalFixedSitemapEntries(t *testing.T) {
	updated := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	legal := systemconfig.LegalDocuments{
		UserAgreement: systemconfig.LegalDocument{Version: "2026-12-03T08:04:05Z"},
		PrivacyPolicy: systemconfig.LegalDocument{Version: "not-a-time"},
	}
	entries := portalFixedSitemapEntries(map[string]time.Time{contentschema.ArticleType: updated}, legal)
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	want := []string{"/", "/news", "/legal/terms", "/legal/privacy"}
	if len(paths) != len(want) {
		t.Fatalf("fixed entries = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("fixed entries = %v, want %v", paths, want)
		}
	}
	if !entries[1].LastMod.Equal(updated) || entries[2].LastMod.Format(time.RFC3339) != "2026-12-03T08:04:05Z" || !entries[3].LastMod.IsZero() || !entries[0].LastMod.IsZero() {
		t.Fatalf("fixed entry lastmod = %+v", entries)
	}
}
