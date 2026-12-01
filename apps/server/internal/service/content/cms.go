package content

import (
	"context"
	"errors"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/fieldpolicy"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	contentschema "vogo/internal/service/content/schema"
	systemservice "vogo/internal/service/system"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type sCms struct{}

var cmsService = &sCms{}

func Cms() *sCms {
	return cmsService
}

func validateCmsStatus(status int, allowed ...int) error {
	for _, value := range allowed {
		if status == value {
			return nil
		}
	}
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "内容状态无效")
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

func (s *sCms) ArticleList(ctx context.Context, req *model.CmsArticleListInput) (*model.CmsArticleListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return s.articleListForTenant(ctx, nil, tenantId, req.Page, req.PageSize, req.Keyword, contentschema.ArticleType, 0, req.Status, false, createdRange, req.Filters)
}

func (s *sCms) ArticleEdit(ctx context.Context, req *model.CmsArticleEditInput) error {
	if err := validateCmsStatus(req.Status, 0, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Title)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		data := do.CmsArticle{
			Title:          req.Title,
			Slug:           slug,
			Summary:        req.Summary,
			Content:        req.Content,
			Cover:          req.Cover,
			Type:           contentschema.ArticleType,
			Status:         req.Status,
			Sort:           req.Sort,
			SeoTitle:       req.SeoTitle,
			SeoKeywords:    req.SeoKeywords,
			SeoDescription: req.SeoDescription,
			UpdatedBy:      userId,
		}
		if req.Id > 0 {
			if err := validateArticleRecordTx(ctx, tx, tenantId, req.Id); err != nil {
				return err
			}
			var current struct {
				Id          int64       `json:"id"`
				PublishedAt *gtime.Time `json:"published_at"`
			}
			if err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Fields("id,published_at").
				Where(do.CmsArticle{Id: req.Id, TenantId: tenantId, Type: contentschema.ArticleType}).
				LockUpdate().
				Scan(&current); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if current.Id == 0 {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
			}
			if req.Status == consts.StatusEnabled && current.PublishedAt == nil {
				data.PublishedAt = gtime.Now()
			}
			result, err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Where(do.CmsArticle{Id: req.Id, TenantId: tenantId, Type: contentschema.ArticleType}).Data(data).Update()
			if err != nil {
				return slugConflictError(err, "文章别名已被占用")
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if affected != 1 {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
			}
			return nil
		}
		data.Id, data.TenantId, data.CreatedBy = utility.GenID(), tenantId, userId
		if req.Status == consts.StatusEnabled {
			data.PublishedAt = gtime.Now()
		}
		_, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(data).Insert()
		return slugConflictError(err, "文章别名已被占用")
	})
}

func (s *sCms) ArticleDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			if err := validateArticleRecordTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
			if err := softDeleteCmsArticleTx(ctx, tx, tenantId, userId, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sCms) ArticleStatus(ctx context.Context, id int64, status int) error {
	if err := validateCmsStatus(status, 0, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := validateArticleRecordTx(ctx, tx, tenantId, id); err != nil {
			return err
		}
		data := do.CmsArticle{Status: status, UpdatedBy: bizctx.UserID(ctx)}
		if status == consts.StatusEnabled {
			var current struct {
				PublishedAt *gtime.Time `json:"published_at"`
			}
			if err := dao.CmsArticle.Ctx(ctx).TX(tx).Fields("published_at").
				Where(do.CmsArticle{Id: id, TenantId: tenantId, Type: contentschema.ArticleType}).LockUpdate().
				Scan(&current); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if current.PublishedAt == nil {
				data.PublishedAt = gtime.Now()
			}
		}
		_, err := dao.CmsArticle.Ctx(ctx).TX(tx).
			Where(do.CmsArticle{Id: id, TenantId: tenantId, Type: contentschema.ArticleType}).
			Data(data).Update()
		return err
	})
}

func (s *sCms) PortalSiteConfig(ctx context.Context, input *model.TenantPublicConfigInput) (*model.TenantPublicConfigOutput, error) {
	return tenantruntime.Service().PublicConfig(ctx, input)
}

func (s *sCms) PortalHome(ctx context.Context, input *model.CmsPortalHomeInput) (*model.CmsPortalHomeOutput, error) {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return nil, err
	}
	var page model.CmsPageItem
	var blocks []model.CmsBlockItem
	var articles []model.CmsArticleItem
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.CmsPage.Ctx(ctx).TX(tx).
			Fields("id,title,slug,status,sort,seo_title,seo_keywords,seo_description,remark,created_at").
			Where(do.CmsPage{TenantId: site.TenantId, Slug: "home", Status: consts.StatusEnabled}).
			WhereNull("deleted_at").Scan(&page); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if page.Id > 0 {
			if err := dao.CmsBlock.Ctx(ctx).TX(tx).
				Fields("id, page_slug, code, title, subtitle, content, image, link_url, extra, status, sort, created_at").
				Where(do.CmsBlock{TenantId: site.TenantId, PageSlug: "home", Status: consts.StatusEnabled}).
				WhereNull("deleted_at").Order("sort ASC, id ASC").Scan(&blocks); err != nil {
				return err
			}
		}
		list, err := s.articleListForTenant(ctx, tx, site.TenantId, 1, 6, "", contentschema.ArticleType, 0, 1, true, listfilter.ListCreatedRange{})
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
	return &model.CmsPortalHomeOutput{Site: *site, Page: page, Blocks: filterPortalSiteBlocks(blocks), Articles: articles}, nil
}

func (s *sCms) PortalArticleList(ctx context.Context, input *model.CmsPortalArticleListInput) (*model.CmsArticleListOutput, error) {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return nil, err
	}
	var output *model.CmsArticleListOutput
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = s.articleListForTenant(ctx, tx, site.TenantId, input.Page, input.PageSize, input.Keyword, contentschema.ArticleType, 0, 1, true, listfilter.ListCreatedRange{})
		return err
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

func (s *sCms) PortalArticleDetail(ctx context.Context, input *model.CmsPortalArticleDetailInput) (*model.CmsArticleItem, error) {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return nil, err
	}
	var item model.CmsArticleItem
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		model := buildCmsArticleModel(ctx, tx, site.TenantId, true).
			Where("a.type", contentschema.ArticleType).Where("a.status", 1)
		if input.Id > 0 {
			model = model.Where("a.id", input.Id)
		} else if input.Slug != "" {
			model = model.Where("a.slug", normalizeCmsSlug(input.Slug))
		} else {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
		}
		if err := model.
			Fields(cmsArticleListFields(true)).
			Scan(&item); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if item.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
	}
	return &item, nil
}

func (s *sCms) articleListForTenant(ctx context.Context, tx gdb.TX, tenantId string, page, pageSize int, keyword, articleType string, categoryId int64, status int, publicOnly bool, createdRange listfilter.ListCreatedRange, advanced ...string) (*model.CmsArticleListOutput, error) {
	dataScope := systemservice.DataScopeContext{Scope: systemservice.DataScopeAll}
	if !publicOnly {
		var err error
		if tx != nil {
			dataScope, err = systemservice.Role().CurrentDataScopeTx(ctx, tx)
		} else {
			dataScope, err = systemservice.Role().CurrentDataScope(ctx)
		}
		if err != nil {
			return nil, err
		}
	}
	rawFilters := ""
	if !publicOnly && len(advanced) > 0 {
		rawFilters = advanced[0]
	}
	filters, err := listfilter.Prepare(ctx, tx, tenantId, "cmsArticle", rawFilters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := buildCmsArticleModel(ctx, tx, tenantId, !publicOnly)
		if keyword != "" {
			keyword := "%" + strings.TrimSpace(keyword) + "%"
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "(a.title ILIKE ? OR a.summary ILIKE ?)"), keyword, keyword)
		}
		// 文章和文档同表，调用方必须指明类型：文章接口只列文章，文档接口只列文档。
		model = model.Where("a.type", articleType)
		if categoryId > 0 {
			model = model.Where("a.category_id", categoryId)
		}
		if publicOnly {
			model = model.Where("a.status", 1)
		} else if status >= 0 {
			model = model.Where("a.status", status)
		}
		if !publicOnly {
			model = systemservice.ApplyDataScopeModelCondition(model, systemservice.DataScopeColumns{
				Alias:        "creator",
				UserIdColumn: "id",
				DeptIdColumn: "dept_id",
			}, dataScope)
		}
		return createdRange.Apply(model, "a.created_at")
	}
	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (page - 1) * pageSize
	var items []model.CmsArticleItem
	if err := buildModel().
		Fields(cmsArticleListFields(!publicOnly)).
		Order("a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC").
		Limit(offset, pageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CmsArticleItem{}
	}
	// 官网公开列表不返回操作人，不查后台账号的姓名和登录名。
	if publicOnly {
		return &model.CmsArticleListOutput{Items: items, Total: total}, nil
	}
	if tx != nil {
		if err := audituser.FillTx(ctx, tx, tenantId, items, func(item *model.CmsArticleItem) *model.AuditInfo {
			return &item.AuditInfo
		}); err != nil {
			return nil, err
		}
	} else if err := audituser.Fill(ctx, tenantId, items, func(item *model.CmsArticleItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &model.CmsArticleListOutput{Items: items, Total: total}, nil
}

func buildCmsArticleModel(ctx context.Context, tx gdb.TX, tenantId string, withCreator bool) *gdb.Model {
	model := dao.CmsArticle.Ctx(ctx)
	if tx != nil {
		model = model.TX(tx)
	}
	model = model.
		As("a").
		LeftJoin("cms_category c", "c.id = a.category_id AND c.tenant_id = a.tenant_id AND c.deleted_at IS NULL").
		Where("a.tenant_id", tenantId)
	if withCreator {
		model = model.LeftJoin("admin_user creator", "creator.id = a.created_by AND creator.tenant_id = a.tenant_id AND creator.deleted_at IS NULL")
	}
	return model
}

// cmsArticleListFields 是文章查询的字段。官网列表页和首页只显示摘要，公开列表不查正文：正文最多 20 万字符，
// 逐篇带回会让一次匿名请求放大成几十 MB；正文只由文章详情返回。
func cmsArticleListFields(includeContent bool) string {
	content := ""
	if includeContent {
		content = "a.content, "
	}
	return `a.id, a.category_id, COALESCE(c.name, '') AS category_name,
		a.title, a.slug, a.summary, ` + content + `a.cover, a.type, a.status, a.sort,
		a.seo_title, a.seo_keywords, a.seo_description, a.published_at,
		a.created_by, a.updated_by, a.created_at, a.updated_at`
}

func softDeleteCmsArticleTx(ctx context.Context, tx gdb.TX, tenantId string, userId, id int64) error {
	if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).
		Where(do.CmsArticle{Id: id, TenantId: tenantId}).
		Data(do.CmsArticle{DeletedBy: userId}).
		Update(); err != nil {
		return err
	}
	_, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{Id: id, TenantId: tenantId}).Delete()
	return err
}

func normalizeCmsBlockItems(items []model.CmsBlockItem) {
	for i := range items {
		if items[i].Extra == nil {
			items[i].Extra = map[string]interface{}{}
		}
	}
}

// slugConflictError 把别名唯一索引冲突转成参数错误。别名在文章、文档各自类型内唯一（uk_cms_article_slug 含 type），
// 冲突是可预期的输入问题，不按内部错误返回。
func slugConflictError(err error, message string) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "uk_cms_article_slug" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
	}
	return err
}
