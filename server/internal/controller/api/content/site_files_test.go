package content

import (
	"crypto/tls"
	"encoding/xml"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"vogo/internal/model"

	"github.com/gogf/gf/v2/net/ghttp"
)

// robots.txt 允许抓取门户，禁止后台、接口、会员中心（含登录注册）和第三方登录回跳，末尾给出当前域名的 sitemap。
func TestRenderRobotsDisallowsPrivatePathsAndLinksTheSitemap(t *testing.T) {
	robots := renderRobots("https://nova.example.com")
	for _, line := range []string{"User-agent: *", "Allow: /", "Disallow: /admin/", "Disallow: /api/", "Disallow: /member", "Disallow: /auth/"} {
		if !strings.Contains(robots, line+"\n") {
			t.Fatalf("robots.txt misses %q:\n%s", line, robots)
		}
	}
	if !strings.HasSuffix(robots, "\nSitemap: https://nova.example.com/sitemap.xml\n") {
		t.Fatalf("robots.txt must end with the sitemap of the request host:\n%s", robots)
	}
}

// sitemap 的地址拼上请求的协议和域名，lastmod 统一为 UTC 的 RFC3339，没有更新时间的页面不输出 lastmod，特殊字符按 XML 转义。
func TestRenderSitemapBuildsAbsoluteURLs(t *testing.T) {
	updated := time.Date(2026, 12, 3, 16, 4, 5, 0, time.FixedZone("CST", 8*3600))
	body, err := renderSitemap("https://nova.example.com", []model.PortalSitemapEntry{
		{Path: "/"},
		{Path: "/news/a&b", LastMod: updated},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.HasPrefix(text, xml.Header) || !strings.Contains(text, `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`) {
		t.Fatalf("sitemap header = %s", text)
	}
	var parsed sitemapURLSet
	if err := xml.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("sitemap is not valid XML: %v", err)
	}
	want := []sitemapURL{
		{Loc: "https://nova.example.com/"},
		{Loc: "https://nova.example.com/news/a&b", LastMod: "2026-12-03T08:04:05Z"},
	}
	if len(parsed.URLs) != len(want) || parsed.URLs[0] != want[0] || parsed.URLs[1] != want[1] {
		t.Fatalf("sitemap urls = %+v, want %+v", parsed.URLs, want)
	}
	if !strings.Contains(text, "a&amp;b") || strings.Contains(text, "<lastmod></lastmod>") {
		t.Fatalf("sitemap must escape locations and omit empty lastmod: %s", text)
	}
}

// 链接的协议只认直连 TLS 或可信代理：直连客户端自带的 X-Forwarded-Proto 不生效；域名取请求的 Host（含端口）。
func TestSiteOriginUsesTrustedSchemeAndRequestHost(t *testing.T) {
	plain := httptest.NewRequest("GET", "http://Nova.Example.com:8080/robots.txt", nil)
	plain.RemoteAddr = "203.0.113.9:1234"
	plain.Header.Set("X-Forwarded-Proto", "https")
	if got := siteOrigin(&ghttp.Request{Request: plain}); got != "http://nova.example.com:8080" {
		t.Fatalf("untrusted forwarded proto: origin = %q", got)
	}
	secure := httptest.NewRequest("GET", "https://nova.example.com/robots.txt", nil)
	secure.TLS = &tls.ConnectionState{}
	if got := siteOrigin(&ghttp.Request{Request: secure}); got != "https://nova.example.com" {
		t.Fatalf("direct TLS: origin = %q", got)
	}
}
