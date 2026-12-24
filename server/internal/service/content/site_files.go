package content

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/portalread"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
)

// PortalSitemapMaxEntries 是一份 sitemap.xml 最多收录的地址数，即 sitemaps.org 协议对单个文件的上限。
const PortalSitemapMaxEntries = 50000

// 门户的页面路径，与 web/apps/portal/src/router.ts 的路由一致。
const (
	portalHomePath         = "/"
	portalNewsPath         = "/news"
	portalDocsPath         = "/docs"
	portalLegalTermsPath   = "/legal/terms"
	portalLegalPrivacyPath = "/legal/privacy"
)

// portalSitemapRow 是 sitemap 查询的一行：内容类型、别名和更新时间。
type portalSitemapRow struct {
	Type      string      `json:"type"`
	Slug      string      `json:"slug"`
	UpdatedAt *gtime.Time `json:"updated_at"`
}

// PortalSiteForHost 按请求域名解析门户租户，规则与官网公开接口相同（PublicConfig：域名匹配不到时回退平台租户）。
// 解析不到租户或租户已停用时返回 gcode.CodeNotFound，robots.txt 和 sitemap.xml 据此返回 404；数据库等内部错误原样返回。
func (s *Service) PortalSiteForHost(ctx context.Context, host string) (*model.TenantPublicConfigOutput, error) {
	site, err := s.PortalSiteConfig(ctx, &model.TenantPublicConfigInput{Host: host})
	if err == nil {
		return site, nil
	}
	return nil, portalSiteError(err)
}

// portalSiteError 把解析不到租户、租户已停用换成站点文件用的「不存在」，其他错误（含官网繁忙）原样返回。
func portalSiteError(err error) error {
	if inputerror.IsClientError(err) && !portalread.IsBusy(err) {
		return inputerror.New(gcode.CodeNotFound.Code(), "content.portal_site_not_found")
	}
	return err
}

// PortalSitemap 返回请求域名对应租户的门户应收录的页面：首页、有内容时的文章列表和文档页、两份协议，
// 然后是已发布的文章和公开文档（文档所在分类和它的全部上级都须启用，与文档接口一致）。内容在租户事务里查询，RLS 和显式的
// tenant_id 条件都只放行当前租户；总数超过 PortalSitemapMaxEntries 时只保留更新时间最新的内容。
func (s *Service) PortalSitemap(ctx context.Context, host string) (*model.PortalSitemapOutput, error) {
	return s.portalSitemap(ctx, host, PortalSitemapMaxEntries)
}

// portalSitemap 按 maxEntries 截断，测试用较小的上限验证截断规则。
func (s *Service) portalSitemap(ctx context.Context, host string, maxEntries int) (*model.PortalSitemapOutput, error) {
	output, err := readPortal(ctx, s, "", host, "sitemap", []string{strconv.Itoa(maxEntries)}, func(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.PortalSitemapOutput, error) {
		return s.loadPortalSitemap(ctx, site, maxEntries)
	})
	if err != nil {
		return nil, portalSiteError(err)
	}
	return output, nil
}

func (s *Service) loadPortalSitemap(ctx context.Context, site *model.TenantPublicConfigOutput, maxEntries int) (*model.PortalSitemapOutput, error) {
	var entries []model.PortalSitemapEntry
	err := tenancy.WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		legal, err := s.configSvc.LegalDocumentsForTenantTx(ctx, tx, site.TenantId)
		if err != nil {
			return err
		}
		latest, err := portalContentLatestTx(ctx, tx, site.TenantId)
		if err != nil {
			return err
		}
		entries = portalFixedSitemapEntries(latest, legal)
		rows, err := portalSitemapRowsTx(ctx, tx, site.TenantId, maxEntries-len(entries))
		if err != nil {
			return err
		}
		for _, row := range rows {
			entries = append(entries, model.PortalSitemapEntry{Path: portalContentPath(row.Type, row.Slug), LastMod: gtimeValue(row.UpdatedAt)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &model.PortalSitemapOutput{Entries: entries}, nil
}

// portalFixedSitemapEntries 是固定收录的页面：文章列表和文档页只在有公开内容时收录（门户导航同样只在有内容时显示），
// lastmod 取该类内容最近的更新时间；协议的 lastmod 取协议版本（正文的最后修改时间）。
func portalFixedSitemapEntries(latest map[string]time.Time, legal systemconfig.LegalDocuments) []model.PortalSitemapEntry {
	entries := []model.PortalSitemapEntry{{Path: portalHomePath}}
	if updatedAt, ok := latest[consts.CmsArticleType]; ok {
		entries = append(entries, model.PortalSitemapEntry{Path: portalNewsPath, LastMod: updatedAt})
	}
	if updatedAt, ok := latest[consts.CmsDocumentType]; ok {
		entries = append(entries, model.PortalSitemapEntry{Path: portalDocsPath, LastMod: updatedAt})
	}
	return append(entries,
		model.PortalSitemapEntry{Path: portalLegalTermsPath, LastMod: legalLastMod(legal.UserAgreement.Version)},
		model.PortalSitemapEntry{Path: portalLegalPrivacyPath, LastMod: legalLastMod(legal.PrivacyPolicy.Version)},
	)
}

// publicPortalContentModel 是门户公开的内容：已发布的文章，以及有效状态为启用的文档分类（自己和全部上级都启用）下已发布的
// 文档；别名为空的无法生成地址，不收录。
func publicPortalContentModel(ctx context.Context, tx gdb.TX, tenantId string) *gdb.Model {
	return buildCmsArticleModel(ctx, tx, tenantId, false).
		Where("a.status", consts.StatusEnabled).
		Where("(a.type = ? OR (a.type = ? AND c.type = ? AND c.path_status = ?))",
			consts.CmsArticleType, consts.CmsDocumentType, consts.CmsDocumentType, consts.StatusEnabled).
		WhereNot("a.slug", "")
}

// portalContentLatestTx 返回各类公开内容最近的更新时间；没有公开内容的类型不出现在结果里。每类按更新时间倒序取最新的
// 一条（idx_cms_article_portal），不把这一类的公开内容全部聚合一遍：大租户 200 万篇时整表聚合约 0.14 秒，取一条约 1 毫秒。
func portalContentLatestTx(ctx context.Context, tx gdb.TX, tenantId string) (map[string]time.Time, error) {
	latest := make(map[string]time.Time, 2)
	for _, contentType := range []string{consts.CmsArticleType, consts.CmsDocumentType} {
		row, err := publicPortalContentModel(ctx, tx, tenantId).
			Where("a.type", contentType).
			Fields("a.updated_at").
			Order("a.updated_at DESC NULLS LAST, a.id DESC").
			One()
		if err != nil {
			return nil, err
		}
		if row.IsEmpty() {
			continue
		}
		latest[contentType] = gtimeValue(row["updated_at"].GTime())
	}
	return latest, nil
}

// portalSitemapRowsTx 按更新时间倒序取最多 limit 条公开内容。idx_cms_article_portal 只收已发布、有别名的未删除内容，
// 并带着这里要的 type、slug：取 5 万条只扫索引（大租户 200 万篇时约 50 毫秒；逐行回表时约 0.2 秒，冷缓存超过 1 秒）。
func portalSitemapRowsTx(ctx context.Context, tx gdb.TX, tenantId string, limit int) ([]portalSitemapRow, error) {
	rows := []portalSitemapRow{}
	if limit <= 0 {
		return rows, nil
	}
	err := publicPortalContentModel(ctx, tx, tenantId).
		Fields("a.type, a.slug, a.updated_at").
		Order("a.updated_at DESC NULLS LAST, a.id DESC").
		Limit(limit).
		Scan(&rows)
	return rows, err
}

// portalContentPath 返回内容在门户的地址：文章是 /news/<别名>，文档是 /docs/<别名>；别名按单个路径段转义。
func portalContentPath(contentType, slug string) string {
	prefix := portalNewsPath
	if contentType == consts.CmsDocumentType {
		prefix = portalDocsPath
	}
	return prefix + "/" + url.PathEscape(slug)
}

// legalLastMod 把协议版本（UTC，RFC3339 秒级）转成时间；无法解析时不输出 lastmod。
func legalLastMod(version string) time.Time {
	parsed, err := time.Parse(time.RFC3339, version)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func gtimeValue(value *gtime.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return value.Time
}
