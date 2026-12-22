package content

import (
	"encoding/xml"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	contentv1 "vogo/api/api/content/v1"
	"vogo/internal/middleware"
	"vogo/internal/model"
	contentservice "vogo/internal/service/content"
	"vogo/utility/viewtime"
)

func mapTenantPublicConfigInput(tenantId, host string) *model.TenantPublicConfigInput {
	return &model.TenantPublicConfigInput{TenantId: tenantId, Host: host}
}

func mapTenantPublicConfigOutput(output *model.TenantPublicConfigOutput) *contentv1.PortalSiteConfigRes {
	return &contentv1.PortalSiteConfigRes{
		TenantId: output.TenantId, Name: output.Name, SystemName: output.SystemName,
		Domain: output.Domain, Logo: output.Logo, Favicon: output.Favicon, PrimaryColor: output.PrimaryColor,
		CopyrightOwner: output.CopyrightOwner, ICP: output.ICP, ServicePhone: output.ServicePhone, ServiceEmail: output.ServiceEmail,
		AdminEntryEnabled: output.AdminEntryEnabled, DefaultHomePath: output.DefaultHomePath,
		RememberAccountEnabled: output.RememberAccountEnabled,
		Template:               output.Template,
		DeveloperPortal:        output.DeveloperPortal,
	}
}

func mapPortalLegalOutput(output *model.PortalLegalOutput) *contentv1.PortalLegalRes {
	return &contentv1.PortalLegalRes{Kind: output.Kind, Title: output.Title, Content: output.Content, Version: output.Version}
}

func mapPortalHomeInput(req *contentv1.PortalHomeReq) *model.CmsPortalHomeInput {
	return &model.CmsPortalHomeInput{TenantId: req.TenantId, Host: req.Host}
}

func mapPortalHomeOutput(output *model.CmsPortalHomeOutput) *contentv1.PortalHomeRes {
	return &contentv1.PortalHomeRes{Site: *mapTenantPublicConfigOutput(&output.Site), Seo: contentv1.PortalHomeSeo{SeoTitle: output.Seo.SeoTitle, SeoKeywords: output.Seo.SeoKeywords, SeoDescription: output.Seo.SeoDescription}, Blocks: mapCmsBlockItems(output.Blocks), Articles: mapCmsArticleSummaryItems(output.Articles), HasDocs: output.HasDocs}
}

func mapPortalArticleListInput(req *contentv1.PortalArticleListReq) *model.CmsPortalArticleListInput {
	return &model.CmsPortalArticleListInput{TenantId: req.TenantId, Host: req.Host, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword}
}

func mapPortalArticleListOutput(output *model.CmsArticleListOutput) *contentv1.PortalArticleListRes {
	return &contentv1.PortalArticleListRes{Items: mapCmsArticleSummaryItems(output.Items), Total: output.Total}
}

func mapPortalArticleDetailInput(req *contentv1.PortalArticleDetailReq) *model.CmsPortalArticleDetailInput {
	return &model.CmsPortalArticleDetailInput{TenantId: req.TenantId, Host: req.Host, Id: req.Id, Slug: req.Slug}
}

func mapPortalArticleDetailOutput(output *model.CmsArticleItem) *contentv1.PortalArticleDetailRes {
	return &contentv1.PortalArticleDetailRes{Item: contentv1.CmsArticleItem{CmsArticleSummaryItem: mapCmsArticleSummaryItem(*output), Content: output.Content}}
}

func mapCmsArticleSummaryItems(items []model.CmsArticleItem) []contentv1.CmsArticleSummaryItem {
	result := make([]contentv1.CmsArticleSummaryItem, 0, len(items))
	for _, item := range items {
		result = append(result, mapCmsArticleSummaryItem(item))
	}
	return result
}

func mapCmsArticleSummaryItem(item model.CmsArticleItem) contentv1.CmsArticleSummaryItem {
	return contentv1.CmsArticleSummaryItem{
		Id: item.Id, Title: item.Title, Slug: item.Slug, Summary: item.Summary, Cover: item.Cover,
		SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription, PublishedAt: viewtime.Format(item.PublishedAt),
	}
}

func mapCmsBlockItems(items []model.CmsBlockItem) []contentv1.CmsBlockItem {
	result := make([]contentv1.CmsBlockItem, 0, len(items))
	for _, item := range items {
		result = append(result, contentv1.CmsBlockItem{
			Code: item.Code, Title: item.Title,
			Subtitle: item.Subtitle, Content: item.Content, Image: item.Image, LinkUrl: item.LinkUrl, Extra: item.Extra,
		})
	}
	return result
}

// siteFileCacheControl 是 robots.txt 和 sitemap.xml 的缓存头：内容随发布变化，5 分钟的短缓存挡住爬虫和 CDN 的重复请求。
const siteFileCacheControl = "public, max-age=300"

const sitemapNamespace = "http://www.sitemaps.org/schemas/sitemap/0.9"

// portalRobotsDisallow 是 robots.txt 不允许抓取的路径：后台和接口，以及门户里不该收录的会员中心（登录、注册也在这一页）
// 和第三方登录回跳页，与 web/apps/portal/src/router.ts 的 /member、/auth/member/callback 一致。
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
func Robots(r *ghttp.Request) {
	if _, err := siteService.PortalSiteForHost(r.GetCtx(), r.Host); err != nil {
		writeSiteFileError(r, err)
		return
	}
	writeSiteFile(r, "text/plain; charset=utf-8", []byte(renderRobots(siteOrigin(r))))
}

// Sitemap 返回请求域名对应门户的 sitemap.xml，只含当前租户公开的页面；解析不到租户时返回 404。
func Sitemap(r *ghttp.Request) {
	output, err := siteService.PortalSitemap(r.GetCtx(), r.Host)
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

var siteService = contentservice.New()
