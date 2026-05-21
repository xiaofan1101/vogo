package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sCms struct{}

var cmsService = &sCms{}

func Cms() *sCms {
	return cmsService
}

func normalizeCmsSlug(slug string) string {
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(slug)))
	return strings.Join(parts, "-")
}

func cmsSlugOrTitle(slug, title string) string {
	slug = normalizeCmsSlug(slug)
	if slug != "" {
		return slug
	}
	return normalizeCmsSlug(title)
}

func (s *sCms) CategoryList(ctx context.Context, req *v1.CmsCategoryListReq) (*v1.CmsCategoryListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "cat.tenant_id = $1 AND cat.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (cat.name ILIKE $%d OR cat.slug ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.Type != "" {
		where += fmt.Sprintf(" AND cat.type = $%d", argIdx)
		args = append(args, req.Type)
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND cat.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("cat", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM cms_category cat"+creatorJoin+" WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT cat.id, cat.pid, cat.name, cat.slug, cat.type, cat.status, cat.sort, cat.remark, cat.created_at FROM cms_category cat%s WHERE %s ORDER BY cat.sort ASC, cat.id ASC LIMIT $%d OFFSET $%d", creatorJoin, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.CmsCategoryItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CmsCategoryItem{}
	}
	return &v1.CmsCategoryListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sCms) CategoryEdit(ctx context.Context, req *v1.CmsCategoryEditReq) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Name)
	now := nowString()
	if req.Pid > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_category", "cat", req.Pid); err != nil {
			return err
		}
	}
	if req.Id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_category", "cat", req.Id); err != nil {
			return err
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE cms_category
			    SET pid=$1, name=$2, slug=$3, type=$4, status=$5, sort=$6, remark=$7, updated_by=$8, updated_at=$9
			  WHERE id=$10 AND tenant_id=$11 AND deleted_at IS NULL`,
			req.Pid, req.Name, slug, req.Type, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO cms_category
		    (id, tenant_id, pid, name, slug, type, status, sort, remark, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		utility.GenID(), tenantId, req.Pid, req.Name, slug, req.Type, req.Status, req.Sort, req.Remark, userId, now,
	)
	return err
}

func (s *sCms) CategoryDelete(ctx context.Context, ids []int64) error {
	return s.softDelete(ctx, "cms_category", ids)
}

func (s *sCms) ArticleList(ctx context.Context, req *v1.CmsArticleListReq) (*v1.CmsArticleListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	return s.articleListForTenant(ctx, tenantId, req.Page, req.PageSize, req.Keyword, req.Type, req.CategoryId, req.Status, false)
}

func (s *sCms) ArticleEdit(ctx context.Context, req *v1.CmsArticleEditReq) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Title)
	now := nowString()
	publishedExpr := "published_at"
	if req.Status == consts.StatusEnabled {
		publishedExpr = "COALESCE(published_at, NOW())"
	}
	if req.CategoryId > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_category", "cat", req.CategoryId); err != nil {
			return err
		}
	}
	if req.Id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_article", "a", req.Id); err != nil {
			return err
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			fmt.Sprintf(`UPDATE cms_article
			    SET category_id=$1, title=$2, slug=$3, summary=$4, content=$5, cover=$6, type=$7,
			        status=$8, sort=$9, seo_title=$10, seo_keywords=$11, seo_description=$12,
			        published_at=%s, updated_by=$13, updated_at=$14
			  WHERE id=$15 AND tenant_id=$16 AND deleted_at IS NULL`, publishedExpr),
			req.CategoryId, req.Title, slug, req.Summary, req.Content, req.Cover, req.Type,
			req.Status, req.Sort, req.SeoTitle, req.SeoKeywords, req.SeoDescription, userId, now, req.Id, tenantId,
		)
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO cms_article
		    (id, tenant_id, category_id, title, slug, summary, content, cover, type, status, sort,
		     seo_title, seo_keywords, seo_description, published_at, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
		         CASE WHEN $10 = 1 THEN NOW() ELSE NULL END, $15, $16)`,
		utility.GenID(), tenantId, req.CategoryId, req.Title, slug, req.Summary, req.Content, req.Cover,
		req.Type, req.Status, req.Sort, req.SeoTitle, req.SeoKeywords, req.SeoDescription, userId, now,
	)
	return err
}

func (s *sCms) ArticleDelete(ctx context.Context, ids []int64) error {
	return s.softDelete(ctx, "cms_article", ids)
}

func (s *sCms) ArticleStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "cms_article", "a", id); err != nil {
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE cms_article
		    SET status=$1, published_at=CASE WHEN $1 = 1 THEN COALESCE(published_at, NOW()) ELSE published_at END,
		        updated_by=$2, updated_at=$3
		  WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userIdFromContext(ctx), nowString(), id, tenantIdFromContext(ctx),
	)
	return err
}

func (s *sCms) BlockList(ctx context.Context, req *v1.CmsBlockListReq) (*v1.CmsBlockListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "b.tenant_id = $1 AND b.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.PageSlug != "" {
		where += fmt.Sprintf(" AND b.page_slug = $%d", argIdx)
		args = append(args, req.PageSlug)
		argIdx++
	}
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (b.title ILIKE $%d OR b.code ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND b.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("b", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM cms_block b"+creatorJoin+" WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT b.id, b.page_slug, b.code, b.title, b.subtitle, b.content, b.image, b.link_url, b.extra, b.status, b.sort, b.created_at FROM cms_block b%s WHERE %s ORDER BY b.sort ASC, b.id ASC LIMIT $%d OFFSET $%d", creatorJoin, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.CmsBlockItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	normalizeCmsBlockItems(items)
	return &v1.CmsBlockListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sCms) BlockEdit(ctx context.Context, req *v1.CmsBlockEditReq) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	pageSlug := cmsSlugOrTitle(req.PageSlug, "home")
	code := normalizeCmsSlug(req.Code)
	extra := req.Extra
	if extra == nil {
		extra = map[string]interface{}{}
	}
	extraBytes, err := json.Marshal(extra)
	if err != nil {
		return err
	}
	now := nowString()
	if req.Id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_block", "b", req.Id); err != nil {
			return err
		}
		_, err = g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE cms_block
			    SET page_slug=$1, code=$2, title=$3, subtitle=$4, content=$5, image=$6, link_url=$7,
			        extra=$8::jsonb, status=$9, sort=$10, updated_by=$11, updated_at=$12
			  WHERE id=$13 AND tenant_id=$14 AND deleted_at IS NULL`,
			pageSlug, code, req.Title, req.Subtitle, req.Content, req.Image, req.LinkUrl,
			string(extraBytes), req.Status, req.Sort, userId, now, req.Id, tenantId,
		)
		return err
	}
	_, err = g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO cms_block
		    (id, tenant_id, page_slug, code, title, subtitle, content, image, link_url, extra, status, sort, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11, $12, $13, $14)`,
		utility.GenID(), tenantId, pageSlug, code, req.Title, req.Subtitle, req.Content, req.Image, req.LinkUrl,
		string(extraBytes), req.Status, req.Sort, userId, now,
	)
	return err
}

func (s *sCms) BlockDelete(ctx context.Context, ids []int64) error {
	return s.softDelete(ctx, "cms_block", ids)
}

func (s *sCms) PortalSiteConfig(ctx context.Context, req *v1.PortalSiteConfigReq) (*v1.PortalSiteConfigRes, error) {
	cfg, err := Tenant().PublicConfig(ctx, &v1.TenantPublicConfigReq{TenantId: req.TenantId, Host: req.Host})
	if err != nil {
		return nil, err
	}
	return (*v1.PortalSiteConfigRes)(cfg), nil
}

func (s *sCms) PortalHome(ctx context.Context, req *v1.PortalHomeReq) (*v1.PortalHomeRes, error) {
	site, err := Tenant().PublicConfig(ctx, &v1.TenantPublicConfigReq{TenantId: req.TenantId, Host: req.Host})
	if err != nil {
		return nil, err
	}
	var blocks []v1.CmsBlockItem
	var articles []v1.CmsArticleItem
	err = Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		if err := g.DB().Ctx(ctx).Raw(
			`SELECT id, page_slug, code, title, subtitle, content, image, link_url, extra, status, sort, created_at
			   FROM cms_block
			  WHERE tenant_id=$1 AND page_slug='home' AND status=1 AND deleted_at IS NULL
			  ORDER BY sort ASC, id ASC`, site.TenantId,
		).Scan(&blocks); err != nil {
			return err
		}
		list, err := s.articleListForTenant(ctx, site.TenantId, 1, 6, "", "", 0, 1, true)
		if err != nil {
			return err
		}
		articles = list.Items
		return nil
	})
	if err != nil {
		return nil, err
	}
	normalizeCmsBlockItems(blocks)
	return &v1.PortalHomeRes{Site: *site, Blocks: blocks, Articles: articles}, nil
}

func (s *sCms) PortalArticleList(ctx context.Context, req *v1.PortalArticleListReq) (*v1.PortalArticleListRes, error) {
	site, err := Tenant().PublicConfig(ctx, &v1.TenantPublicConfigReq{TenantId: req.TenantId, Host: req.Host})
	if err != nil {
		return nil, err
	}
	var res *v1.CmsArticleListRes
	err = Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		var err error
		res, err = s.articleListForTenant(ctx, site.TenantId, req.Page, req.PageSize, req.Keyword, req.Type, 0, 1, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &v1.PortalArticleListRes{Items: res.Items, Total: res.Total}, nil
}

func (s *sCms) PortalArticleDetail(ctx context.Context, req *v1.PortalArticleDetailReq) (*v1.PortalArticleDetailRes, error) {
	site, err := Tenant().PublicConfig(ctx, &v1.TenantPublicConfigReq{TenantId: req.TenantId, Host: req.Host})
	if err != nil {
		return nil, err
	}
	var item v1.CmsArticleItem
	err = Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		where := "a.tenant_id=$1 AND a.status=1 AND a.deleted_at IS NULL"
		args := []interface{}{site.TenantId}
		if req.Id > 0 {
			where += " AND a.id=$2"
			args = append(args, req.Id)
		} else if req.Slug != "" {
			where += " AND a.slug=$2"
			args = append(args, normalizeCmsSlug(req.Slug))
		} else {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
		}
		return g.DB().Ctx(ctx).Raw(buildPortalArticleDetailQuery(where), args...).Scan(&item)
	})
	if err != nil {
		return nil, err
	}
	if item.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
	}
	return &v1.PortalArticleDetailRes{Item: item}, nil
}

func buildPortalArticleDetailQuery(where string) string {
	return `
			SELECT a.id, a.category_id, COALESCE(c.name, '') AS category_name,
			       a.title, a.slug, a.summary, a.content, a.cover, a.type, a.status, a.sort,
			       a.seo_title, a.seo_keywords, a.seo_description, a.published_at, a.created_at
			  FROM cms_article a
			  LEFT JOIN cms_category c ON c.id=a.category_id AND c.tenant_id=a.tenant_id AND c.deleted_at IS NULL
			 WHERE ` + where
}

func (s *sCms) articleListForTenant(ctx context.Context, tenantId string, page, pageSize int, keyword, articleType string, categoryId int64, status int, publicOnly bool) (*v1.CmsArticleListRes, error) {
	where := "a.tenant_id = $1 AND a.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	if keyword != "" {
		where += fmt.Sprintf(" AND (a.title ILIKE $%d OR a.summary ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(keyword)+"%")
		argIdx++
	}
	if articleType != "" {
		where += fmt.Sprintf(" AND a.type = $%d", argIdx)
		args = append(args, articleType)
		argIdx++
	}
	if categoryId > 0 {
		where += fmt.Sprintf(" AND a.category_id = $%d", argIdx)
		args = append(args, categoryId)
		argIdx++
	}
	if publicOnly {
		where += " AND a.status = 1"
	} else if status >= 0 {
		where += fmt.Sprintf(" AND a.status = $%d", argIdx)
		args = append(args, status)
		argIdx++
	}
	creatorJoin := ""
	if !publicOnly {
		dataScope, err := Role().CurrentDataScope(ctx)
		if err != nil {
			return nil, err
		}
		creatorJoin = buildCreatorDataScopeJoin("a", "creator")
		dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
		where += dataScopeCondition
		args = append(args, dataScopeArgs...)
		argIdx = nextIdx
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM cms_article a"+creatorJoin+" WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (page - 1) * pageSize
	query := fmt.Sprintf(`
		SELECT a.id, a.category_id, COALESCE(c.name, '') AS category_name,
		       a.title, a.slug, a.summary, a.content, a.cover, a.type, a.status, a.sort,
		       a.seo_title, a.seo_keywords, a.seo_description, a.published_at, a.created_at
		  FROM cms_article a
		  `+creatorJoin+`
		  LEFT JOIN cms_category c ON c.id=a.category_id AND c.tenant_id=a.tenant_id AND c.deleted_at IS NULL
		 WHERE %s
		 ORDER BY a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, pageSize, offset)
	var items []v1.CmsArticleItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CmsArticleItem{}
	}
	return &v1.CmsArticleListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sCms) softDelete(ctx context.Context, table string, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	now := nowString()
	switch table {
	case "cms_category", "cms_article", "cms_block":
	default:
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "无效的数据表")
	}
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, table, "target", id); err != nil {
			return err
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			fmt.Sprintf(`UPDATE %s SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`, table),
			userId, now, id, tenantId,
		); err != nil {
			return err
		}
	}
	return nil
}

func normalizeCmsBlockItems(items []v1.CmsBlockItem) {
	for i := range items {
		if items[i].Extra == nil {
			items[i].Extra = map[string]interface{}{}
		}
	}
}

func portalHostFromRequest(ctx context.Context) string {
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		return r.Host
	}
	return ""
}
