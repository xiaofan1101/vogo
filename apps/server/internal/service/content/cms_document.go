package content

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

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
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func cmsDocumentParamError(key string) error {
	return inputerror.Invalid(key)
}

func (s *sCms) DocumentCategoryList(ctx context.Context, input *model.CmsCategoryListInput) (*model.CmsCategoryListOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var output model.CmsCategoryListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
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
		return cmsDocumentParamError("content.category_slug_required")
	}
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if input.Id > 0 {
			if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, input.Id, true); err != nil {
				return err
			}
		}
		if input.Pid > 0 {
			if input.Pid == input.Id {
				return cmsDocumentParamError("content.category_self_parent")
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
					return cmsDocumentParamError("content.category_move_to_descendant")
				}
			}
		}
		if input.Id > 0 {
			result, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{Id: input.Id, TenantId: tenantID, Type: consts.CmsDocumentType}).
				Data(do.CmsCategory{Pid: input.Pid, Name: strings.TrimSpace(input.Name), Slug: slug,
					Status: input.Status, Sort: input.Sort, Remark: input.Remark, UpdatedBy: userID}).
				Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected != 1 {
				return cmsDocumentParamError("content.category_not_found")
			}
			return nil
		}
		_, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{
			Id: snowflake.GenID(), TenantId: tenantID, Pid: input.Pid, Name: strings.TrimSpace(input.Name), Slug: slug,
			Type: consts.CmsDocumentType, Status: input.Status, Sort: input.Sort, Remark: input.Remark, CreatedBy: userID,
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
			exists, err := lockDocumentCategoryTx(ctx, tx, tenantID, id, true)
			if err != nil {
				return err
			}
			if !exists {
				return cmsDocumentParamError("content.category_not_found")
			}
			if err := checkCategoryDataScopeTx(ctx, tx, id); err != nil {
				return err
			}
			children, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{TenantId: tenantID, Pid: id, Type: consts.CmsDocumentType}).Count()
			if err != nil {
				return err
			}
			documents, err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Where(do.CmsArticle{TenantId: tenantID, CategoryId: id, Type: consts.CmsDocumentType}).Count()
			if err != nil {
				return err
			}
			if children > 0 || documents > 0 {
				return cmsDocumentParamError("content.category_not_empty")
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "cms_category", id, true); err != nil {
				return err
			}
			if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).
				Data(do.CmsCategory{DeletedBy: userID}).Update(); err != nil {
				return err
			}
			if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).Delete(); err != nil {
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
				Where(do.CmsCategory{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).
				Data(do.CmsCategory{Status: status, UpdatedBy: userID}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return cmsDocumentParamError("content.category_not_found")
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
			input.Keyword, consts.CmsDocumentType, input.CategoryId, input.Status, false, listfilter.ListCreatedRange{})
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
		return cmsDocumentParamError("content.document_slug_required")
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
		// 发布、下线和改已发布的文档都要求“发布文档”权限，与状态接口一致：已发布文档的改动会立即公开。
		// 只有新增或编辑权限时，新建只能存草稿，修改只能改草稿和已下线的文档且保持原状态。
		if input.Status != current.Status || current.Status == consts.StatusEnabled {
			if err := systemaccess.RequireAccessCode(ctx, documentPublishPermission, "content.document_publish_forbidden"); err != nil {
				return err
			}
		}
		data := do.CmsArticle{
			CategoryId: input.CategoryId, Title: strings.TrimSpace(input.Title), Slug: slug,
			Summary: input.Summary, Content: input.Content, Type: consts.CmsDocumentType, Status: input.Status, Sort: input.Sort,
			SeoTitle: input.SeoTitle, SeoKeywords: input.SeoKeywords, SeoDescription: input.SeoDescription,
		}
		if input.Id > 0 {
			data.UpdatedBy = userID
			if input.Status == consts.StatusEnabled && current.PublishedAt == nil {
				data.PublishedAt = gtime.Now()
			}
			result, err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Where(do.CmsArticle{Id: input.Id, TenantId: tenantID, Type: consts.CmsDocumentType}).Data(data).Update()
			if err != nil {
				return slugConflictError(err, "content.document_slug_taken")
			}
			affected, _ := result.RowsAffected()
			if affected != 1 {
				return cmsDocumentParamError("content.document_not_found")
			}
			return nil
		}
		data.Id = snowflake.GenID()
		data.TenantId = tenantID
		data.CreatedBy = userID
		if input.Status == consts.StatusEnabled {
			data.PublishedAt = gtime.Now()
		}
		_, err = dao.CmsArticle.Ctx(ctx).TX(tx).Data(data).Insert()
		return slugConflictError(err, "content.document_slug_taken")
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
			if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "cms_article", id); err != nil {
				return err
			}
			if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).
				Data(do.CmsArticle{DeletedBy: userID}).Update(); err != nil {
				return err
			}
			if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).Delete(); err != nil {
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
				Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).Scan(&current); err != nil {
				if pgmodel.IsNoRows(err) {
					return cmsDocumentParamError("content.document_not_found")
				}
				return err
			}
			if current.PublishedAt == nil {
				data.PublishedAt = gtime.Now()
			}
		}
		result, err := dao.CmsArticle.Ctx(ctx).TX(tx).
			Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).Data(data).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected != 1 {
			return cmsDocumentParamError("content.document_not_found")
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
		categories, err := s.publicDocumentCategoriesTx(ctx, tx, site.TenantId)
		if err != nil {
			return err
		}
		documents, err := publicDocumentArticlesTx(ctx, tx, site.TenantId)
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
		return nil, cmsDocumentParamError("content.keyword_too_long")
	}
	var output model.CmsArticleListOutput
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		buildModel := func() *gdb.Model {
			query := buildCmsArticleModel(ctx, tx, site.TenantId, false).
				Where("a.type", consts.CmsDocumentType).
				Where("a.status", consts.StatusEnabled).
				Where("c.type", consts.CmsDocumentType).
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
		return nil, cmsDocumentParamError("content.document_not_found")
	}
	var item model.CmsArticleItem
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := buildCmsArticleModel(ctx, tx, site.TenantId, false).
			Where("a.type", consts.CmsDocumentType).
			Where("a.status", consts.StatusEnabled).
			Where("a.slug", slug).
			Where("c.type", consts.CmsDocumentType).
			Where("c.status", consts.StatusEnabled).
			Fields(cmsDocumentFields(true)).Scan(&item); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if item.Id == 0 {
		return nil, cmsDocumentParamError("content.document_not_found")
	}
	return &item, nil
}

func (s *sCms) documentCategoryModel(ctx context.Context, tx gdb.TX, tenantID, keyword string, status int, dataScope systemaccess.DataScopeContext, publicOnly bool) *gdb.Model {
	query := dao.CmsCategory.Ctx(ctx).TX(tx).As("cat").Where("cat.tenant_id", tenantID).Where("cat.type", consts.CmsDocumentType)
	if publicOnly {
		query = query.Where("cat.status", consts.StatusEnabled)
	} else {
		query = query.LeftJoin("admin_user creator", "creator.id = cat.created_by AND creator.tenant_id = cat.tenant_id AND creator.deleted_at IS NULL")
		query = systemaccess.ApplyDataScopeModelCondition(query, systemaccess.DataScopeColumns{Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"}, dataScope)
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

// publicDocumentCategoriesTx 返回公开文档目录的分类：只含启用的文档分类，不查操作人。
func (s *sCms) publicDocumentCategoriesTx(ctx context.Context, tx gdb.TX, tenantID string) ([]model.CmsCategoryItem, error) {
	items := []model.CmsCategoryItem{}
	err := s.documentCategoryModel(ctx, tx, tenantID, "", consts.StatusEnabled, systemaccess.DataScopeContext{}, true).
		Fields("cat.id, cat.pid, cat.name, cat.slug, cat.status, cat.sort, cat.remark, cat.created_by, cat.updated_by, cat.created_at, cat.updated_at").
		Order("cat.sort ASC, cat.id ASC").Scan(&items)
	return items, err
}

// publicDocumentArticlesTx 返回公开文档目录的文档：只含启用分类下已发布的文档，不含正文。
func publicDocumentArticlesTx(ctx context.Context, tx gdb.TX, tenantID string) ([]model.CmsArticleItem, error) {
	items := []model.CmsArticleItem{}
	err := buildCmsArticleModel(ctx, tx, tenantID, false).
		Where("a.type", consts.CmsDocumentType).Where("a.status", consts.StatusEnabled).
		Where("c.type", consts.CmsDocumentType).Where("c.status", consts.StatusEnabled).
		Fields(cmsDocumentFields(false)).
		Order("a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC").Scan(&items)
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
		return cmsDocumentParamError("content.category_not_found")
	}
	exists, err := lockDocumentCategoryTx(ctx, tx, tenantID, id, false)
	if err != nil {
		return err
	}
	if !exists {
		return cmsDocumentParamError("content.category_not_found")
	}
	if checkDataScope {
		return checkCategoryDataScopeTx(ctx, tx, id)
	}
	return nil
}

// lockDocumentCategoryTx 锁定一个文档分类行，返回它是否存在。往分类下挂文档或子分类时加共享锁，删除分类时加排他锁
// 后再统计子项：两者互斥，删除不会在挂入的校验和提交之间完成，留下指向已删除分类的文档或子分类。
func lockDocumentCategoryTx(ctx context.Context, tx gdb.TX, tenantID string, id int64, exclusive bool) (bool, error) {
	query := dao.CmsCategory.Ctx(ctx).TX(tx).Fields("id").
		Where(do.CmsCategory{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType})
	if exclusive {
		query = query.LockUpdate()
	} else {
		query = query.LockShared()
	}
	value, err := query.Value()
	if err != nil {
		return false, err
	}
	return !value.IsEmpty(), nil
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
		Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).LockUpdate().Scan(&state); err != nil {
		if pgmodel.IsNoRows(err) {
			return state, cmsDocumentParamError("content.document_not_found")
		}
		return state, err
	}
	return state, nil
}

func validateDocumentArticleTx(ctx context.Context, tx gdb.TX, tenantID string, id int64) error {
	count, err := dao.CmsArticle.Ctx(ctx).TX(tx).
		Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).Count()
	if err != nil {
		return err
	}
	if count != 1 {
		return cmsDocumentParamError("content.document_not_found")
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
			Where(do.CmsCategory{Id: parentID, TenantId: tenantID, Type: consts.CmsDocumentType}).Scan(&row); err != nil {
			if pgmodel.IsNoRows(err) {
				return false, cmsDocumentParamError("content.category_not_found")
			}
			return false, err
		}
		parentID = row.Pid
	}
	return false, nil
}
