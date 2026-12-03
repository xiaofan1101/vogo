package content

import (
	"context"
	"net/url"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	contentschema "vogo/internal/service/content/schema"
	systemconfig "vogo/internal/service/system/config"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/internal/tenancy"
)

// PortalSitemapMaxEntries 是一份 sitemap.xml 最多收录的地址数，即 sitemaps.org 协议对单个文件的上限。
const PortalSitemapMaxEntries = 50000

// 门户的页面路径，与 apps/portal/src/router.ts 的路由一致。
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
func (s *sCms) PortalSiteForHost(ctx context.Context, host string) (*model.TenantPublicConfigOutput, error) {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{Host: host})
	if err == nil {
		return site, nil
	}
	if _, ok := inputerror.ClientMessage(err); ok {
		return nil, gerror.WrapCode(gcode.CodeNotFound, err, "门户站点不存在")
	}
	return nil, err
}

// PortalSitemap 返回请求域名对应租户的门户应收录的页面：首页、有内容时的文章列表和文档中心、两份协议，
// 然后是已发布的文章和公开文档（文档所在分类须启用，与文档中心接口一致）。内容在租户事务里查询，RLS 和显式的
// tenant_id 条件都只放行当前租户；总数超过 PortalSitemapMaxEntries 时只保留更新时间最新的内容。
func (s *sCms) PortalSitemap(ctx context.Context, host string) (*model.PortalSitemapOutput, error) {
	return s.portalSitemap(ctx, host, PortalSitemapMaxEntries)
}

// portalSitemap 按 maxEntries 截断，测试用较小的上限验证截断规则。
func (s *sCms) portalSitemap(ctx context.Context, host string, maxEntries int) (*model.PortalSitemapOutput, error) {
	site, err := s.PortalSiteForHost(ctx, host)
	if err != nil {
		return nil, err
	}
	var entries []model.PortalSitemapEntry
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		legal, err := systemconfig.Config().LegalDocumentsForTenantTx(ctx, tx, site.TenantId)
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

// portalFixedSitemapEntries 是固定收录的页面：文章列表和文档中心只在有公开内容时收录（门户导航同样只在有内容时显示），
// lastmod 取该类内容最近的更新时间；协议的 lastmod 取协议版本（正文的最后修改时间）。
func portalFixedSitemapEntries(latest map[string]time.Time, legal systemconfig.LegalDocuments) []model.PortalSitemapEntry {
	entries := []model.PortalSitemapEntry{{Path: portalHomePath}}
	if updatedAt, ok := latest[contentschema.ArticleType]; ok {
		entries = append(entries, model.PortalSitemapEntry{Path: portalNewsPath, LastMod: updatedAt})
	}
	if updatedAt, ok := latest[contentschema.DocumentType]; ok {
		entries = append(entries, model.PortalSitemapEntry{Path: portalDocsPath, LastMod: updatedAt})
	}
	return append(entries,
		model.PortalSitemapEntry{Path: portalLegalTermsPath, LastMod: legalLastMod(legal.UserAgreement.Version)},
		model.PortalSitemapEntry{Path: portalLegalPrivacyPath, LastMod: legalLastMod(legal.PrivacyPolicy.Version)},
	)
}

// publicPortalContentModel 是门户公开的内容：已发布的文章，以及启用的文档分类下已发布的文档；别名为空的无法生成地址，不收录。
func publicPortalContentModel(ctx context.Context, tx gdb.TX, tenantId string) *gdb.Model {
	return buildCmsArticleModel(ctx, tx, tenantId, false).
		Where("a.status", consts.StatusEnabled).
		Where("(a.type = ? OR (a.type = ? AND c.type = ? AND c.status = ?))",
			contentschema.ArticleType, contentschema.DocumentType, contentschema.DocumentType, consts.StatusEnabled).
		WhereNot("a.slug", "")
}

// portalContentLatestTx 返回各类公开内容最近的更新时间；没有公开内容的类型不出现在结果里。
func portalContentLatestTx(ctx context.Context, tx gdb.TX, tenantId string) (map[string]time.Time, error) {
	var rows []portalSitemapRow
	if err := publicPortalContentModel(ctx, tx, tenantId).
		Fields("a.type, MAX(a.updated_at) AS updated_at").
		Group("a.type").
		Scan(&rows); err != nil {
		return nil, err
	}
	latest := make(map[string]time.Time, len(rows))
	for _, row := range rows {
		latest[row.Type] = gtimeValue(row.UpdatedAt)
	}
	return latest, nil
}

// portalSitemapRowsTx 按更新时间倒序取最多 limit 条公开内容。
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
	if contentType == contentschema.DocumentType {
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
