package content

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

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

func cmsDocumentParamError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func (s *sCms) DocumentTree(ctx context.Context) (*model.CmsDocumentTreeOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var output model.CmsDocumentTreeOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemservice.Role().CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		categories, err := s.documentCategoriesTx(ctx, tx, tenantID, "", -1, dataScope, false)
		if err != nil {
			return err
		}
		documents, err := s.documentArticlesTx(ctx, tx, tenantID, "", 0, -1, dataScope, false, true)
		if err != nil {
			return err
		}
		output.Categories = categories
		output.Documents = documents
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &output, nil
}

func (s *sCms) DocumentCategoryList(ctx context.Context, input *model.CmsCategoryListInput) (*model.CmsCategoryListOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var output model.CmsCategoryListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemservice.Role().CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		buildModel := func() *gdb.Model {
			return s.documentCategoryModel(ctx, tx, tenantID, strings.TrimSpace(input.Keyword), input.Status, dataScope, false)
		}
		total, err := buildModel().Count()
		if err != nil {
			return err
		}
		items := []model.CmsCategoryItem{}
		if err := buildModel().
			Fields("cat.id, cat.pid, cat.name, cat.slug, cat.status, cat.sort, cat.remark, cat.created_by, cat.updated_by, cat.created_at, cat.updated_at").
			Order("cat.sort ASC, cat.id ASC").
			Limit((input.Page-1)*input.PageSize, input.PageSize).
			Scan(&items); err != nil {
			return err
		}
		if err := audituser.FillTx(ctx, tx, tenantID, items, func(item *model.CmsCategoryItem) *model.AuditInfo {
			return &item.AuditInfo
		}); err != nil {
			return err
		}
		output.Items = items
		output.Total = total
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &output, nil
}

func (s *sCms) DocumentCategorySave(ctx context.Context, input *model.CmsCategoryEditInput) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(input.Slug, input.Name)
	if slug == "" {
		return cmsDocumentParamError("文档分类标识不能为空")
	}
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if input.Id > 0 {
			if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, input.Id, true); err != nil {
				return err
			}
		}
		if input.Pid > 0 {
			if input.Pid == input.Id {
				return cmsDocumentParamError("文档分类不能以自身为上级")
			}
			if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, input.Pid, true); err != nil {
				return err
			}
			if input.Id > 0 {
				cyclic, err := documentCategoryCreatesCycleTx(ctx, tx, tenantID, input.Id, input.Pid)
				if err != nil {
					return err
				}
				if cyclic {
					return cmsDocumentParamError("文档分类不能移动到自己的下级")
				}
			}
		}
		if input.Id > 0 {
			result, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{Id: input.Id, TenantId: tenantID, Type: contentschema.DocumentType}).
				Data(do.CmsCategory{Pid: input.Pid, Name: strings.TrimSpace(input.Name), Slug: slug,
					Status: input.Status, Sort: input.Sort, Remark: input.Remark, UpdatedBy: userID}).
				Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected != 1 {
				return cmsDocumentParamError("文档分类不存在")
			}
			return nil
		}
		_, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{
			Id: utility.GenID(), TenantId: tenantID, Pid: input.Pid, Name: strings.TrimSpace(input.Name), Slug: slug,
			Type: contentschema.DocumentType, Status: input.Status, Sort: input.Sort, Remark: input.Remark, CreatedBy: userID,
		}).Insert()
		return err
	})
}

func (s *sCms) DocumentCategoryDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, id, true); err != nil {
				return err
			}
			children, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{TenantId: tenantID, Pid: id, Type: contentschema.DocumentType}).Count()
			if err != nil {
				return err
			}
			documents, err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Where(do.CmsArticle{TenantId: tenantID, CategoryId: id, Type: contentschema.DocumentType}).Count()
			if err != nil {
				return err
			}
			if children > 0 || documents > 0 {
				return cmsDocumentParamError("文档分类下仍有子分类或文档，不能删除")
			}
			if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).
				Data(do.CmsCategory{DeletedBy: userID}).Update(); err != nil {
				return err
			}
			if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sCms) DocumentCategoryStatus(ctx context.Context, ids []int64, status int) error {
	if err := validateCmsStatus(status, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, id, true); err != nil {
				return err
			}
			result, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).
				Data(do.CmsCategory{Status: status, UpdatedBy: userID}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return cmsDocumentParamError("文档分类不存在")
			}
		}
		return nil
	})
}

func (s *sCms) DocumentList(ctx context.Context, input *model.CmsArticleListInput) (*model.CmsArticleListOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var output *model.CmsArticleListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = s.articleListForTenant(ctx, tx, tenantID, input.Page, input.PageSize,
			input.Keyword, contentschema.DocumentType, input.CategoryId, input.Status, false, listfilter.ListCreatedRange{})
		return err
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

func (s *sCms) DocumentSave(ctx context.Context, input *model.CmsArticleEditInput) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(input.Slug, input.Title)
	if slug == "" {
		return cmsDocumentParamError("文档标识不能为空")
	}
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, input.CategoryId, true); err != nil {
			return err
		}
		if input.Id > 0 {
			if err := validateDocumentArticleTx(ctx, tx, tenantID, input.Id); err != nil {
				return err
			}
		}
		current, err := currentDocumentStateTx(ctx, tx, tenantID, input.Id)
		if err != nil {
			return err
		}
		// 新建时只能存草稿，修改时只能保持原状态；发布、下线要求“发布文档”权限，与状态接口一致。
		if input.Status != current.Status {
			if err := systemservice.RequireAccessCode(ctx, documentPublishPermission, "修改文档发布状态需要“发布文档”权限"); err != nil {
				return err
			}
		}
		data := do.CmsArticle{
			CategoryId: input.CategoryId, Title: strings.TrimSpace(input.Title), Slug: slug,
			Summary: input.Summary, Content: input.Content, Type: contentschema.DocumentType, Status: input.Status, Sort: input.Sort,
			SeoTitle: input.SeoTitle, SeoKeywords: input.SeoKeywords, SeoDescription: input.SeoDescription,
		}
		if input.Id > 0 {
			data.UpdatedBy = userID
			if input.Status == consts.StatusEnabled && current.PublishedAt == nil {
				data.PublishedAt = gtime.Now()
			}
			result, err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Where(do.CmsArticle{Id: input.Id, TenantId: tenantID, Type: contentschema.DocumentType}).Data(data).Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected != 1 {
				return cmsDocumentParamError("文档不存在")
			}
			return nil
		}
		data.Id = utility.GenID()
		data.TenantId = tenantID
		data.CreatedBy = userID
		if input.Status == consts.StatusEnabled {
			data.PublishedAt = gtime.Now()
		}
		_, err = dao.CmsArticle.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
}

func (s *sCms) DocumentDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			if err := validateDocumentArticleTx(ctx, tx, tenantID, id); err != nil {
				return err
			}
			if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).
				Data(do.CmsArticle{DeletedBy: userID}).Update(); err != nil {
				return err
			}
			if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sCms) DocumentStatus(ctx context.Context, id int64, status int) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := validateDocumentArticleTx(ctx, tx, tenantID, id); err != nil {
			return err
		}
		data := do.CmsArticle{Status: status, UpdatedBy: bizctx.UserID(ctx)}
		if status == consts.StatusEnabled {
			var current struct {
				PublishedAt *gtime.Time `json:"published_at"`
			}
			if err := dao.CmsArticle.Ctx(ctx).TX(tx).Fields("published_at").
				Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).Scan(&current); err != nil {
				if dbmodel.IsNoRows(err) {
					return cmsDocumentParamError("文档不存在")
				}
				return err
			}
			if current.PublishedAt == nil {
				data.PublishedAt = gtime.Now()
			}
		}
		result, err := dao.CmsArticle.Ctx(ctx).TX(tx).
			Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).Data(data).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected != 1 {
			return cmsDocumentParamError("文档不存在")
		}
		return nil
	})
}

func (s *sCms) PublicDocumentTree(ctx context.Context, input *model.CmsDocumentPublicInput) (*model.CmsDocumentTreeOutput, error) {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return nil, err
	}
	var output model.CmsDocumentTreeOutput
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		categories, err := s.documentCategoriesTx(ctx, tx, site.TenantId, "", consts.StatusEnabled, systemservice.DataScopeContext{}, true)
		if err != nil {
			return err
		}
		documents, err := s.documentArticlesTx(ctx, tx, site.TenantId, "", 0, consts.StatusEnabled, systemservice.DataScopeContext{}, true, false)
		if err != nil {
			return err
		}
		output.Categories = categories
		output.Documents = documents
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &output, nil
}

func (s *sCms) PublicDocumentSearch(ctx context.Context, input *model.CmsDocumentSearchInput) (*model.CmsArticleListOutput, error) {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return nil, err
	}
	page, pageSize := input.Page, input.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	keyword := strings.TrimSpace(input.Keyword)
	if len([]rune(keyword)) > 100 {
		return nil, cmsDocumentParamError("搜索关键词不能超过100个字符")
	}
	var output model.CmsArticleListOutput
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		buildModel := func() *gdb.Model {
			query := buildCmsArticleModel(ctx, tx, site.TenantId, false).
				Where("a.type", contentschema.DocumentType).
				Where("a.status", consts.StatusEnabled).
				Where("c.type", contentschema.DocumentType).
				Where("c.status", consts.StatusEnabled)
			if keyword != "" {
				like := "%" + keyword + "%"
				query = query.Where(fieldpolicy.KeywordSQL(ctx, "(a.title ILIKE ? OR a.summary ILIKE ? OR a.content ILIKE ?)"), like, like, like)
			}
			return query
		}
		total, err := buildModel().Count()
		if err != nil {
			return err
		}
		items := []model.CmsArticleItem{}
		if err := buildModel().Fields(cmsDocumentFields(false)).
			Order("a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC").
			Limit((page-1)*pageSize, pageSize).Scan(&items); err != nil {
			return err
		}
		output.Items = items
		output.Total = total
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &output, nil
}

func (s *sCms) PublicDocumentDetail(ctx context.Context, input *model.CmsDocumentDetailInput) (*model.CmsArticleItem, error) {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return nil, err
	}
	slug := normalizeCmsSlug(input.Slug)
	if slug == "" {
		return nil, cmsDocumentParamError("文档不存在")
	}
	var item model.CmsArticleItem
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := buildCmsArticleModel(ctx, tx, site.TenantId, false).
			Where("a.type", contentschema.DocumentType).
			Where("a.status", consts.StatusEnabled).
			Where("a.slug", slug).
			Where("c.type", contentschema.DocumentType).
			Where("c.status", consts.StatusEnabled).
			Fields(cmsDocumentFields(true)).Scan(&item); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if item.Id == 0 {
		return nil, cmsDocumentParamError("文档不存在")
	}
	return &item, nil
}

func (s *sCms) documentCategoryModel(ctx context.Context, tx gdb.TX, tenantID, keyword string, status int, dataScope systemservice.DataScopeContext, publicOnly bool) *gdb.Model {
	query := dao.CmsCategory.Ctx(ctx).TX(tx).As("cat").Where("cat.tenant_id", tenantID).Where("cat.type", contentschema.DocumentType)
	if publicOnly {
		query = query.Where("cat.status", consts.StatusEnabled)
	} else {
		query = query.LeftJoin("admin_user creator", "creator.id = cat.created_by AND creator.tenant_id = cat.tenant_id AND creator.deleted_at IS NULL")
		query = systemservice.ApplyDataScopeModelCondition(query, systemservice.DataScopeColumns{Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"}, dataScope)
		if status >= 0 {
			query = query.Where("cat.status", status)
		}
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where(fieldpolicy.KeywordSQL(ctx, "(cat.name ILIKE ? OR cat.slug ILIKE ?)"), like, like)
	}
	return query
}

func (s *sCms) documentCategoriesTx(ctx context.Context, tx gdb.TX, tenantID, keyword string, status int, dataScope systemservice.DataScopeContext, publicOnly bool) ([]model.CmsCategoryItem, error) {
	items := []model.CmsCategoryItem{}
	err := s.documentCategoryModel(ctx, tx, tenantID, keyword, status, dataScope, publicOnly).
		Fields("cat.id, cat.pid, cat.name, cat.slug, cat.status, cat.sort, cat.remark, cat.created_by, cat.updated_by, cat.created_at, cat.updated_at").
		Order("cat.sort ASC, cat.id ASC").Scan(&items)
	if err == nil && !publicOnly {
		err = audituser.FillTx(ctx, tx, tenantID, items, func(item *model.CmsCategoryItem) *model.AuditInfo {
			return &item.AuditInfo
		})
	}
	return items, err
}

func (s *sCms) documentArticlesTx(ctx context.Context, tx gdb.TX, tenantID, keyword string, categoryID int64, status int, dataScope systemservice.DataScopeContext, publicOnly, includeContent bool) ([]model.CmsArticleItem, error) {
	query := buildCmsArticleModel(ctx, tx, tenantID, !publicOnly).
		Where("a.type", contentschema.DocumentType)
	if publicOnly {
		query = query.Where("a.status", consts.StatusEnabled).Where("c.type", contentschema.DocumentType).Where("c.status", consts.StatusEnabled)
	} else {
		query = systemservice.ApplyDataScopeModelCondition(query, systemservice.DataScopeColumns{Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"}, dataScope)
		if status >= 0 {
			query = query.Where("a.status", status)
		}
	}
	if categoryID > 0 {
		query = query.Where("a.category_id", categoryID)
	}
	if keyword != "" {
		like := "%" + strings.TrimSpace(keyword) + "%"
		query = query.Where(fieldpolicy.KeywordSQL(ctx, "(a.title ILIKE ? OR a.summary ILIKE ?)"), like, like)
	}
	items := []model.CmsArticleItem{}
	err := query.Fields(cmsDocumentFields(includeContent)).
		Order("a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC").Scan(&items)
	if err == nil && !publicOnly {
		err = audituser.FillTx(ctx, tx, tenantID, items, func(item *model.CmsArticleItem) *model.AuditInfo {
			return &item.AuditInfo
		})
	}
	return items, err
}

func cmsDocumentFields(includeContent bool) string {
	content := "'' AS content"
	if includeContent {
		content = "a.content"
	}
	return `a.id, a.category_id, COALESCE(c.name, '') AS category_name,
		a.title, a.slug, a.summary, ` + content + `, '' AS cover, a.type, a.status, a.sort,
		a.seo_title, a.seo_keywords, a.seo_description, a.published_at,
		a.created_by, a.updated_by, a.created_at, a.updated_at`
}

func ValidateDocumentCategoryTx(ctx context.Context, tx gdb.TX, tenantID string, id int64, checkDataScope bool) error {
	if id <= 0 {
		return cmsDocumentParamError("文档分类不存在")
	}
	count, err := dao.CmsCategory.Ctx(ctx).TX(tx).
		Where(do.CmsCategory{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).Count()
	if err != nil {
		return err
	}
	if count != 1 {
		return cmsDocumentParamError("文档分类不存在")
	}
	if checkDataScope {
		return checkCategoryDataScopeTx(ctx, tx, id)
	}
	return nil
}

// documentPublishPermission 是发布、下线文档要求的权限码，状态接口和保存接口共用。
const documentPublishPermission = "cms:doc:publish"

type documentState struct {
	Status      int         `json:"status"`
	PublishedAt *gtime.Time `json:"published_at"`
}

// currentDocumentStateTx 锁定并返回文档当前的状态；id 为 0（新建）时返回草稿状态。
func currentDocumentStateTx(ctx context.Context, tx gdb.TX, tenantID string, id int64) (documentState, error) {
	var state documentState
	if id == 0 {
		return state, nil
	}
	if err := dao.CmsArticle.Ctx(ctx).TX(tx).Fields("status,published_at").
		Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).LockUpdate().Scan(&state); err != nil {
		if dbmodel.IsNoRows(err) {
			return state, cmsDocumentParamError("文档不存在")
		}
		return state, err
	}
	return state, nil
}

func validateDocumentArticleTx(ctx context.Context, tx gdb.TX, tenantID string, id int64) error {
	count, err := dao.CmsArticle.Ctx(ctx).TX(tx).
		Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: contentschema.DocumentType}).Count()
	if err != nil {
		return err
	}
	if count != 1 {
		return cmsDocumentParamError("文档不存在")
	}
	return checkArticleDataScopeTx(ctx, tx, id)
}

func documentCategoryCreatesCycleTx(ctx context.Context, tx gdb.TX, tenantID string, id, parentID int64) (bool, error) {
	seen := map[int64]struct{}{}
	for parentID > 0 {
		if parentID == id {
			return true, nil
		}
		if _, ok := seen[parentID]; ok {
			return true, nil
		}
		seen[parentID] = struct{}{}
		var row struct {
			Pid int64 `json:"pid"`
		}
		if err := dao.CmsCategory.Ctx(ctx).TX(tx).Fields("pid").
			Where(do.CmsCategory{Id: parentID, TenantId: tenantID, Type: contentschema.DocumentType}).Scan(&row); err != nil {
			if dbmodel.IsNoRows(err) {
				return false, cmsDocumentParamError("文档分类不存在")
			}
			return false, err
		}
		parentID = row.Pid
	}
	return false, nil
}
