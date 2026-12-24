package content

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	configservice "vogo/internal/service/system/config"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type Service struct {
	configSvc        *configservice.Service
	tenantRuntimeSvc *tenantruntime.Service
}

func New() *Service {
	return &Service{
		configSvc:        configservice.New(),
		tenantRuntimeSvc: tenantruntime.New(),
	}
}

func validateCmsStatus(status int, allowed ...int) error {
	for _, value := range allowed {
		if status == value {
			return nil
		}
	}
	return inputerror.New(consts.CodeParamInvalid, "content.status_invalid")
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

func (s *Service) ArticleList(ctx context.Context, req *model.CmsArticleListInput) (*model.CmsArticleListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return s.articleListForTenant(ctx, nil, tenantId, req.Page, req.PageSize, req.Keyword, consts.CmsArticleType, 0, req.Status, false, createdRange, req.Filters)
}

func (s *Service) ArticleCreate(ctx context.Context, req *model.CmsArticleCreateInput) error {
	if err := validateCmsStatus(req.Status, 0, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Title)
	return writePortalContent(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		position, orderErr := pgmodel.ManualOrder(dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{TenantId: tenantId, Type: consts.CmsArticleType}), req.Sort, true, 0)
		if orderErr != nil {
			return orderErr
		}
		data := do.CmsArticle{
			Title:          req.Title,
			Slug:           slug,
			Summary:        req.Summary,
			Content:        req.Content,
			Cover:          req.Cover,
			Type:           consts.CmsArticleType,
			Status:         req.Status,
			Sort:           position,
			SeoTitle:       req.SeoTitle,
			SeoKeywords:    req.SeoKeywords,
			SeoDescription: req.SeoDescription,
			UpdatedBy:      userId,
		}

		data.Id, data.TenantId, data.CreatedBy = snowflake.GenID(), tenantId, userId
		if req.Status == consts.StatusEnabled {
			data.PublishedAt = gtime.Now()
		}
		_, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(data).Insert()
		return slugConflictError(err, "content.article_slug_taken")
	})
}

func (s *Service) ArticleUpdate(ctx context.Context, req *model.CmsArticleUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	if err := validateCmsStatus(req.Status, 0, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Title)
	return writePortalContent(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		position, orderErr := pgmodel.ManualOrder(dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{TenantId: tenantId, Type: consts.CmsArticleType}), req.Sort, false, 0)
		if orderErr != nil {
			return orderErr
		}
		data := do.CmsArticle{
			Title:          req.Title,
			Slug:           slug,
			Summary:        req.Summary,
			Content:        req.Content,
			Cover:          req.Cover,
			Type:           consts.CmsArticleType,
			Status:         req.Status,
			Sort:           position,
			SeoTitle:       req.SeoTitle,
			SeoKeywords:    req.SeoKeywords,
			SeoDescription: req.SeoDescription,
			UpdatedBy:      userId,
		}

		if err := validateArticleRecordTx(ctx, tx, tenantId, req.Id); err != nil {
			return err
		}
		var current struct {
			Id          int64       `json:"id"`
			PublishedAt *gtime.Time `json:"published_at"`
		}
		if err := dao.CmsArticle.Ctx(ctx).TX(tx).
			Fields("id,published_at").
			Where(do.CmsArticle{Id: req.Id, TenantId: tenantId, Type: consts.CmsArticleType}).
			LockUpdate().
			Scan(&current); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if current.Id == 0 {
			return inputerror.New(consts.CodeParamInvalid, "content.article_not_found")
		}
		if req.Status == consts.StatusEnabled && current.PublishedAt == nil {
			data.PublishedAt = gtime.Now()
		}
		result, err := dao.CmsArticle.Ctx(ctx).TX(tx).
			Where(do.CmsArticle{Id: req.Id, TenantId: tenantId, Type: consts.CmsArticleType}).Data(data).Update()
		if err != nil {
			return slugConflictError(err, "content.article_slug_taken")
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return inputerror.New(consts.CodeParamInvalid, "content.article_not_found")
		}
		return nil
	})
}

func (s *Service) ArticleDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return writePortalContent(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *Service) ArticleStatus(ctx context.Context, ids []int64, status int) error {
	return setPublicationStatus(ctx, ids, status, consts.CmsArticleType)
}

// 文章和文档共表。先锁定同类型内容并复核所有创建人范围，再写入，重新上线保留首次发布时间。
func setPublicationStatus(ctx context.Context, ids []int64, status int, kind string) error {
	if err := validateCmsStatus(status, 0, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	if status == 0 && len(ids) > 1 {
		return inputerror.Invalid("common.status_invalid")
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return writePortalContent(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var records []struct {
			Id          int64       `json:"id"`
			Status      int         `json:"status"`
			PublishedAt *gtime.Time `json:"published_at"`
		}
		query := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{TenantId: tenant, Type: kind})
		if err := query.Clone().WhereIn("id", ids).Fields("id,status,published_at").OrderAsc("id").LockUpdate().Scan(&records); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if len(records) != len(ids) {
			if kind == consts.CmsDocumentType {
				return cmsDocumentParamError("content.document_not_found")
			}
			return inputerror.Invalid("content.article_not_found")
		}
		var firstPublish, other []int64
		for _, record := range records {
			if err := checkArticleDataScopeTx(ctx, tx, record.Id); err != nil {
				return err
			}
			switch status {
			case consts.StatusEnabled:
				if record.Status != 0 && record.Status != consts.StatusDisabled {
					return inputerror.Invalid("data.changed")
				}
				if record.PublishedAt == nil {
					firstPublish = append(firstPublish, record.Id)
					continue
				}
			case consts.StatusDisabled:
				if record.Status != consts.StatusEnabled {
					return inputerror.Invalid("data.changed")
				}
			}
			other = append(other, record.Id)
		}
		// 首次发布的记录写入同一时间，其他记录不更新 published_at。每批最多两次更新。
		update := func(group []int64, publishedAt *gtime.Time) error {
			if len(group) == 0 {
				return nil
			}
			result, err := query.Clone().WhereIn("id", group).Data(do.CmsArticle{Status: status, PublishedAt: publishedAt, UpdatedBy: bizctx.UserID(ctx)}).Update()
			return pgmodel.RequireAffected(result, err, len(group), "data.changed")
		}
		if err := update(firstPublish, gtime.Now()); err != nil {
			return err
		}
		return update(other, nil)
	})
}

func (s *Service) PortalSiteConfig(ctx context.Context, input *model.TenantPublicConfigInput) (*model.TenantPublicConfigOutput, error) {
	return readPortal(ctx, s, input.TenantId, input.Host, "site", nil, func(_ context.Context, site *model.TenantPublicConfigOutput) (*model.TenantPublicConfigOutput, error) {
		return site, nil
	})
}

func (s *Service) PortalHome(ctx context.Context, input *model.CmsPortalHomeInput) (*model.CmsPortalHomeOutput, error) {
	return readPortal(ctx, s, input.TenantId, input.Host, "home", nil, s.loadPortalHome)
}

func (s *Service) loadPortalHome(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.CmsPortalHomeOutput, error) {
	var seo model.CmsSiteSeoInput
	var blocks map[string]model.CmsBlockItem
	var articles []model.CmsArticleItem
	var hasDocs bool
	err := tenancy.WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		if seo, err = loadSiteSeoTx(ctx, tx, site.TenantId); err != nil {
			return err
		}
		if blocks, err = loadSiteSectionsTx(ctx, tx, site.TenantId); err != nil {
			return err
		}
		list, err := s.articleListForTenant(ctx, tx, site.TenantId, 1, 6, "", consts.CmsArticleType, 0, 1, true, listfilter.ListCreatedRange{})
		if err != nil {
			return err
		}
		articles = list.Items
		hasDocs, err = publicDocumentsExistTx(ctx, tx, site.TenantId)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &model.CmsPortalHomeOutput{Site: *site, Seo: seo, Blocks: filterPortalSiteBlocks(blocks), Articles: articles, HasDocs: hasDocs}, nil
}

func (s *Service) PortalArticleList(ctx context.Context, input *model.CmsPortalArticleListInput) (*model.CmsArticleListOutput, error) {
	kind := "articles"
	if strings.TrimSpace(input.Keyword) != "" {
		kind = "" // 搜索词千变万化，缓存留不住，只限制同时查库的数量。
	}
	return readPortal(ctx, s, input.TenantId, input.Host, kind, pageParams(input.Page, input.PageSize), func(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.CmsArticleListOutput, error) {
		var output *model.CmsArticleListOutput
		err := tenancy.WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
			var err error
			output, err = s.articleListForTenant(ctx, tx, site.TenantId, input.Page, input.PageSize, input.Keyword, consts.CmsArticleType, 0, 1, true, listfilter.ListCreatedRange{})
			return err
		})
		return output, err
	})
}

func (s *Service) PortalArticleDetail(ctx context.Context, input *model.CmsPortalArticleDetailInput) (*model.CmsArticleItem, error) {
	slug := normalizeCmsSlug(input.Slug)
	if input.Id <= 0 && slug == "" {
		return nil, inputerror.New(consts.CodeParamInvalid, "content.article_not_found")
	}
	params := []string{strconv.FormatInt(input.Id, 10), slug}
	return readPortal(ctx, s, input.TenantId, input.Host, "article", params, func(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.CmsArticleItem, error) {
		var item model.CmsArticleItem
		err := tenancy.WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
			query := buildCmsArticleModel(ctx, tx, site.TenantId, true).
				Where("a.type", consts.CmsArticleType).Where("a.status", 1)
			if input.Id > 0 {
				query = query.Where("a.id", input.Id)
			} else {
				query = query.Where("a.slug", slug)
			}
			if err := query.Fields(cmsArticleListFields(true)).Scan(&item); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if item.Id == 0 {
			return nil, inputerror.New(consts.CodeParamInvalid, "content.article_not_found")
		}
		return &item, nil
	})
}

// publishedOrder 是文章、文档列表的顺序（别名 a），走 idx_cms_article_list。
const publishedOrder = "a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC"

func (s *Service) articleListForTenant(ctx context.Context, tx gdb.TX, tenantId string, page, pageSize int, keyword, articleType string, categoryId int64, status int, publicOnly bool, createdRange listfilter.ListCreatedRange, advanced ...string) (*model.CmsArticleListOutput, error) {
	// 后台和门户的文章、文档列表都是页面列表：总数先数到 pgmodel.ListTotalCap 条，门户只能翻看前面这些，
	// 不把这一类的全部文章数一遍（门户列表是匿名接口，每次请求都数）。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if publicOnly {
		if err := pgmodel.CheckPortalListPage(page, pageSize); err != nil {
			return nil, err
		}
	}
	dataScope := systemaccess.DataScopeContext{Scope: systemaccess.DataScopeAll}
	if !publicOnly {
		var err error
		if tx != nil {
			dataScope, err = systemaccess.CurrentDataScopeTx(ctx, tx)
		} else {
			dataScope, err = systemaccess.CurrentDataScope(ctx)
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
			keyword := pgmodel.LikeContains(strings.TrimSpace(keyword))
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "(a.title ILIKE ? OR a.summary ILIKE ?)"), keyword, keyword)
		}
		// 文章和文档同表，调用方必须指明类型：文章接口只列文章，文档接口只列文档。
		model = model.Where("a.type", articleType)
		if !publicOnly && articleType == consts.CmsDocumentType && categoryId > 0 {
			model = filterDocumentCategoryBranch(model, tenantId, categoryId)
		}
		if publicOnly {
			model = model.Where("a.status", 1)
		} else if status >= 0 {
			model = model.Where("a.status", status)
		}
		if !publicOnly {
			model = systemaccess.ApplyDataScopeModelCondition(model, systemaccess.DataScopeColumns{
				Alias:        "creator",
				UserIdColumn: "id",
				DeptIdColumn: "dept_id",
			}, dataScope)
		}
		return createdRange.Apply(model, "a.created_at")
	}
	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}
	pageModel, err := pgmodel.LargePage(buildModel(), "a.id", publishedOrder, pgmodel.ListPage{Page: page, Size: pageSize, Total: total, TotalCapped: totalCapped})
	if err != nil {
		return nil, err
	}
	var items []model.CmsArticleItem
	if err := pageModel.Fields(cmsArticleListFields(!publicOnly)).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CmsArticleItem{}
	}
	// 官网公开列表不返回操作人，不查后台账号的姓名和登录名。
	if publicOnly {
		return &model.CmsArticleListOutput{Items: items, Total: total, TotalCapped: totalCapped}, nil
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
	return &model.CmsArticleListOutput{Items: items, Total: total, TotalCapped: totalCapped}, nil
}

func buildCmsArticleModel(ctx context.Context, tx gdb.TX, tenantId string, withCreator bool) *gdb.Model {
	model := dao.CmsArticle.Ctx(ctx)
	if tx != nil {
		model = model.TX(tx)
	}
	model = model.
		As("a").
		LeftJoin("cms_category c", "c.id = a.category_id AND c.tenant_id = a.tenant_id AND c.deleted_at IS NULL").
		Where("a.tenant_id", tenantId).
		// 连表的「未删除」已写在连接条件里，不要 GoFrame 再给连表在 WHERE 里补一遍（恒为真，但规划器因此不能去掉只为取名称的
		// 连表：数总数时要逐行连分类和操作人，大租户上 1 万条要约 0.17 秒，去掉后约 5 毫秒）；文章自己的未删除条件显式写出。
		Unscoped().WhereNull("a.deleted_at")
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
	if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "cms_article", id); err != nil {
		return err
	}
	if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).
		Where(do.CmsArticle{Id: id, TenantId: tenantId}).
		Data(do.CmsArticle{DeletedBy: userId}).
		Update(); err != nil {
		return err
	}
	_, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{Id: id, TenantId: tenantId}).Delete()
	return err
}

// slugConflictError 把别名唯一索引冲突转成参数错误。别名在文章、文档各自类型内唯一（uk_cms_article_slug 含 type），
// 冲突是可预期的输入问题，不按内部错误返回。
func slugConflictError(err error, key string) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "uk_cms_article_slug" {
		return inputerror.Invalid(key)
	}
	return err
}
