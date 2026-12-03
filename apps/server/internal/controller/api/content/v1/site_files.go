package v1

import (
	"encoding/xml"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/middleware"
	"vogo/internal/model"
	contentservice "vogo/internal/service/content"
)

// siteFileCacheControl 是 robots.txt 和 sitemap.xml 的缓存头：内容随发布变化，5 分钟的短缓存挡住爬虫和 CDN 的重复请求。
const siteFileCacheControl = "public, max-age=300"

const sitemapNamespace = "http://www.sitemaps.org/schemas/sitemap/0.9"

// portalRobotsDisallow 是 robots.txt 不允许抓取的路径：后台和接口，以及门户里不该收录的会员中心（登录、注册也在这一页）
// 和第三方登录回跳页，与 apps/portal/src/router.ts 的 /member、/auth/member/callback 一致。
var portalRobotsDisallow = []string{"/admin/", "/api/", "/member", "/auth/"}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

// Robots 返回请求域名对应门户的 robots.txt，租户按官网公开接口的规则解析；解析不到租户时返回 404。
func (c *cPortal) Robots(r *ghttp.Request) {
	if _, err := contentservice.Cms().PortalSiteForHost(r.GetCtx(), r.Host); err != nil {
		writeSiteFileError(r, err)
		return
	}
	writeSiteFile(r, "text/plain; charset=utf-8", []byte(renderRobots(siteOrigin(r))))
}

// Sitemap 返回请求域名对应门户的 sitemap.xml，只含当前租户公开的页面；解析不到租户时返回 404。
func (c *cPortal) Sitemap(r *ghttp.Request) {
	output, err := contentservice.Cms().PortalSitemap(r.GetCtx(), r.Host)
	if err != nil {
		writeSiteFileError(r, err)
		return
	}
	body, err := renderSitemap(siteOrigin(r), output.Entries)
	if err != nil {
		r.SetError(err)
		return
	}
	writeSiteFile(r, "application/xml; charset=utf-8", body)
}

// siteOrigin 是站点文件里链接使用的 <scheme>://<host>：协议只认直连 TLS 或可信代理的 X-Forwarded-Proto，
// 域名取请求的 Host（含端口），与租户解析使用的域名一致。
func siteOrigin(r *ghttp.Request) string {
	return middleware.RequestScheme(r.Request) + "://" + strings.ToLower(r.Host)
}

func renderRobots(origin string) string {
	var builder strings.Builder
	builder.WriteString("User-agent: *\nAllow: /\n")
	for _, path := range portalRobotsDisallow {
		builder.WriteString("Disallow: " + path + "\n")
	}
	builder.WriteString("\nSitemap: " + origin + "/sitemap.xml\n")
	return builder.String()
}

func renderSitemap(origin string, entries []model.PortalSitemapEntry) ([]byte, error) {
	set := sitemapURLSet{Xmlns: sitemapNamespace, URLs: make([]sitemapURL, 0, len(entries))}
	for _, entry := range entries {
		item := sitemapURL{Loc: origin + entry.Path}
		if !entry.LastMod.IsZero() {
			item.LastMod = entry.LastMod.UTC().Format(time.RFC3339)
		}
		set.URLs = append(set.URLs, item)
	}
	body, err := xml.Marshal(set)
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}

func writeSiteFile(r *ghttp.Request, contentType string, body []byte) {
	r.Response.Header().Set("Content-Type", contentType)
	r.Response.Header().Set("Cache-Control", siteFileCacheControl)
	r.Response.Write(body)
}

// writeSiteFileError 对解析不到的租户返回纯文本 404；其他错误交给统一响应记录日志并返回通用的 500。
func writeSiteFileError(r *ghttp.Request, err error) {
	if gerror.Code(err).Code() != gcode.CodeNotFound.Code() {
		r.SetError(err)
		return
	}
	r.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.WriteStatus(http.StatusNotFound)
}
