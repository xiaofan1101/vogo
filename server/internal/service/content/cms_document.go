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
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func cmsDocumentParamError(key string) error {
	return inputerror.Invalid(key)
}

func (s *Service) DocumentCategoryList(ctx context.Context, input *model.CmsCategoryListInput) (*model.CmsCategoryListOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var output model.CmsCategoryListOutput
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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
			Order(listfilter.Order(ctx, "docCategory", "cat.", "cat.sort ASC, cat.id ASC")).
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

func (s *Service) DocumentCategoryCreate(ctx context.Context, input *model.CmsCategoryCreateInput) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(input.Slug, input.Name)
	if slug == "" {
		return cmsDocumentParamError("content.category_slug_required")
	}
	return writePortalContent(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := lockDocumentCategoryTreeTx(ctx, tx, tenantID); err != nil {
			return err
		}

		if input.Pid > 0 {
			if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, input.Pid, true); err != nil {
				return err
			}

		}
		pathStatus, err := documentCategoryPathStatusTx(ctx, tx, tenantID, input.Pid, input.Status)
		if err != nil {
			return err
		}
		position, orderErr := pgmodel.ManualOrder(dao.CmsCategory.Ctx(ctx).TX(tx).Where(do.CmsCategory{TenantId: tenantID, Type: consts.CmsDocumentType}), input.Sort, true, 0)
		if orderErr != nil {
			return orderErr
		}
		data := do.CmsCategory{Pid: input.Pid, Name: strings.TrimSpace(input.Name), Slug: slug,
			Status: input.Status, Sort: position, Remark: input.Remark}

		data.Id, data.TenantId, data.Type, data.CreatedBy = snowflake.GenID(), tenantID, consts.CmsDocumentType, userID
		data.PathStatus = pathStatus
		_, err = dao.CmsCategory.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
}

func (s *Service) DocumentCategoryUpdate(ctx context.Context, input *model.CmsCategoryUpdateInput) error {
	if input.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(input.Slug, input.Name)
	if slug == "" {
		return cmsDocumentParamError("content.category_slug_required")
	}
	return writePortalContent(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := lockDocumentCategoryTreeTx(ctx, tx, tenantID); err != nil {
			return err
		}

		if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, input.Id, true); err != nil {
			return err
		}

		if input.Pid > 0 {
			if input.Pid == input.Id {
				return cmsDocumentParamError("content.category_self_parent")
			}
			if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, input.Pid, true); err != nil {
				return err
			}

			cyclic, err := documentCategoryCreatesCycleTx(ctx, tx, tenantID, input.Id, input.Pid)
			if err != nil {
				return err
			}
			if cyclic {
				return cmsDocumentParamError("content.category_move_to_descendant")
			}

		}
		pathStatus, err := documentCategoryPathStatusTx(ctx, tx, tenantID, input.Pid, input.Status)
		if err != nil {
			return err
		}
		position, orderErr := pgmodel.ManualOrder(dao.CmsCategory.Ctx(ctx).TX(tx).Where(do.CmsCategory{TenantId: tenantID, Type: consts.CmsDocumentType}), input.Sort, false, 0)
		if orderErr != nil {
			return orderErr
		}
		data := do.CmsCategory{Pid: input.Pid, Name: strings.TrimSpace(input.Name), Slug: slug,
			Status: input.Status, Sort: position, Remark: input.Remark}

		data.UpdatedBy = userID
		return updateDocumentCategoryTx(ctx, tx, tenantID, input.Id, data, pathStatus)
	})
}

// updateDocumentCategoryTx 保存编辑后的分类 id（data 是要写的列，含按新上级算好的有效状态 pathStatus）；它的有效状态变了时
// 整枝重算下级的有效状态。调用方已持有分类树的写锁。
func updateDocumentCategoryTx(ctx context.Context, tx gdb.TX, tenantID string, id int64, data do.CmsCategory, pathStatus int) error {
	where := do.CmsCategory{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}
	var before struct {
		PathStatus int `json:"path_status"`
	}
	if err := dao.CmsCategory.Ctx(ctx).TX(tx).Fields("path_status").Where(where).Scan(&before); err != nil {
		if pgmodel.IsNoRows(err) {
			return cmsDocumentParamError("content.category_not_found")
		}
		return err
	}
	data.PathStatus = pathStatus
	result, err := dao.CmsCategory.Ctx(ctx).TX(tx).Where(where).Data(data).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return cmsDocumentParamError("content.category_not_found")
	}
	// 下级的有效状态只取决于这个分类的有效状态：只改名、排序或换到有效状态相同的上级下面时，下级不用重算。
	if before.PathStatus == pathStatus {
		return nil
	}
	return refreshDocumentCategoryDescendantsTx(ctx, tx, tenantID, id)
}

func (s *Service) DocumentCategoryDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	return writePortalContent(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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

func (s *Service) DocumentCategoryStatus(ctx context.Context, ids []int64, status int) error {
	if err := validateCmsStatus(status, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	return writePortalContent(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := lockDocumentCategoryTreeTx(ctx, tx, tenantID); err != nil {
			return err
		}
		for _, id := range ids {
			if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, id, true); err != nil {
				return err
			}
			if err := setDocumentCategoryStatusTx(ctx, tx, tenantID, id, status, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

// setDocumentCategoryStatusTx 改一个分类的状态，同时按上级的有效状态改它自己的有效状态，再整枝重算下级的。
// 调用方已持有分类树的写锁。
func setDocumentCategoryStatusTx(ctx context.Context, tx gdb.TX, tenantID string, id int64, status int, userID int64) error {
	where := do.CmsCategory{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}
	var current struct {
		Pid int64 `json:"pid"`
	}
	if err := dao.CmsCategory.Ctx(ctx).TX(tx).Fields("pid").Where(where).Scan(&current); err != nil {
		if pgmodel.IsNoRows(err) {
			return cmsDocumentParamError("content.category_not_found")
		}
		return err
	}
	pathStatus, err := documentCategoryPathStatusTx(ctx, tx, tenantID, current.Pid, status)
	if err != nil {
		return err
	}
	result, err := dao.CmsCategory.Ctx(ctx).TX(tx).Where(where).
		Data(do.CmsCategory{Status: status, PathStatus: pathStatus, UpdatedBy: userID}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return cmsDocumentParamError("content.category_not_found")
	}
	return refreshDocumentCategoryDescendantsTx(ctx, tx, tenantID, id)
}

func (s *Service) DocumentList(ctx context.Context, input *model.CmsArticleListInput) (*model.CmsArticleListOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var output *model.CmsArticleListOutput
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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

func (s *Service) DocumentCreate(ctx context.Context, input *model.CmsArticleCreateInput) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(input.Slug, input.Title)
	if slug == "" {
		return cmsDocumentParamError("content.document_slug_required")
	}
	return writePortalContent(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, input.CategoryId, true); err != nil {
			return err
		}

		// 新建时仅草稿无需发布权限。
		if input.Status != 0 {
			if err := systemaccess.RequireAccessCode(ctx, documentPublishPermission, "content.document_publish_forbidden"); err != nil {
				return err
			}
		}
		position, orderErr := pgmodel.ManualOrder(dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{TenantId: tenantID, Type: consts.CmsDocumentType}), input.Sort, true, 0)
		if orderErr != nil {
			return orderErr
		}
		data := do.CmsArticle{
			CategoryId: input.CategoryId, Title: strings.TrimSpace(input.Title), Slug: slug,
			Summary: input.Summary, Content: input.Content, Type: consts.CmsDocumentType, Status: input.Status, Sort: position,
			SeoTitle: input.SeoTitle, SeoKeywords: input.SeoKeywords, SeoDescription: input.SeoDescription,
		}

		data.Id = snowflake.GenID()
		data.TenantId = tenantID
		data.CreatedBy = userID
		if input.Status == consts.StatusEnabled {
			data.PublishedAt = gtime.Now()
		}
		_, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(data).Insert()
		return slugConflictError(err, "content.document_slug_taken")
	})
}

func (s *Service) DocumentUpdate(ctx context.Context, input *model.CmsArticleUpdateInput) error {
	if input.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(input.Slug, input.Title)
	if slug == "" {
		return cmsDocumentParamError("content.document_slug_required")
	}
	return writePortalContent(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, input.CategoryId, true); err != nil {
			return err
		}

		if err := validateDocumentArticleTx(ctx, tx, tenantID, input.Id); err != nil {
			return err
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
		position, orderErr := pgmodel.ManualOrder(dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{TenantId: tenantID, Type: consts.CmsDocumentType}), input.Sort, false, 0)
		if orderErr != nil {
			return orderErr
		}
		data := do.CmsArticle{
			CategoryId: input.CategoryId, Title: strings.TrimSpace(input.Title), Slug: slug,
			Summary: input.Summary, Content: input.Content, Type: consts.CmsDocumentType, Status: input.Status, Sort: position,
			SeoTitle: input.SeoTitle, SeoKeywords: input.SeoKeywords, SeoDescription: input.SeoDescription,
		}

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
	})
}

func (s *Service) DocumentDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	return writePortalContent(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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

func (s *Service) DocumentStatus(ctx context.Context, ids []int64, status int) error {
	return setPublicationStatus(ctx, ids, status, consts.CmsDocumentType)
}

func (s *Service) PublicDocumentSearch(ctx context.Context, input *model.CmsDocumentSearchInput) (*model.CmsArticleListOutput, error) {
	page, pageSize := publicDocumentPage(input.Page, input.PageSize)
	keyword := strings.TrimSpace(input.Keyword)
	if len([]rune(keyword)) > 100 {
		return nil, cmsDocumentParamError("content.keyword_too_long")
	}
	// 门户文档搜索是匿名的页面列表：总数只数到 pgmodel.ListTotalCap 条，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckPortalListPage(page, pageSize); err != nil {
		return nil, err
	}
	// 搜索词千变万化，缓存留不住，只限制同时查库的数量。
	return readPortal(ctx, s, input.TenantId, input.Host, "", nil, func(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.CmsArticleListOutput, error) {
		var output model.CmsArticleListOutput
		err := tenancy.WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
			buildModel := func() *gdb.Model {
				query := publicDocumentModel(ctx, tx, site.TenantId)
				if keyword != "" {
					like := pgmodel.LikeContains(keyword)
					query = query.Where(fieldpolicy.KeywordSQL(ctx, "(a.title ILIKE ? OR a.summary ILIKE ? OR a.content ILIKE ?)"), like, like, like)
				}
				return query
			}
			total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
			if err != nil {
				return err
			}
			pageModel, err := pgmodel.LargePage(buildModel(), "a.id", publishedOrder, pgmodel.ListPage{Page: page, Size: pageSize, Total: total, TotalCapped: totalCapped})
			if err != nil {
				return err
			}
			items := []model.CmsArticleItem{}
			if err := pageModel.Fields(cmsDocumentFields(false)).Scan(&items); err != nil {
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
	})
}

// PublicDocumentDetail 返回门户能看到的一篇文档和它所在分类的分类链（门户按分类链逐层展开目录）。草稿、已下线的文档和
// 所在分类自己或上级停用的文档都按文档不存在返回。
func (s *Service) PublicDocumentDetail(ctx context.Context, input *model.CmsDocumentDetailInput) (*model.CmsDocumentDetailOutput, error) {
	slug := normalizeCmsSlug(input.Slug)
	if slug == "" {
		return nil, cmsDocumentParamError("content.document_not_found")
	}
	return readPortal(ctx, s, input.TenantId, input.Host, "document", []string{slug}, func(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.CmsDocumentDetailOutput, error) {
		output := model.CmsDocumentDetailOutput{CategoryPath: []model.CmsDocumentCategoryItem{}}
		err := tenancy.WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
			if err := publicDocumentModel(ctx, tx, site.TenantId).Where("a.slug", slug).
				Fields(cmsDocumentFields(true)).Scan(&output.Item); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if output.Item.Id == 0 {
				return nil
			}
			path, err := publicCategoryPathTx(ctx, tx, site.TenantId, output.Item.CategoryId)
			if err != nil {
				return err
			}
			output.CategoryPath = path
			return nil
		})
		if err != nil {
			return nil, err
		}
		if output.Item.Id == 0 {
			return nil, cmsDocumentParamError("content.document_not_found")
		}
		return &output, nil
	})
}

func (s *Service) documentCategoryModel(ctx context.Context, tx gdb.TX, tenantID, keyword string, status int, dataScope systemaccess.DataScopeContext, publicOnly bool) *gdb.Model {
	query := dao.CmsCategory.Ctx(ctx).TX(tx).As("cat").Where("cat.tenant_id", tenantID).Where("cat.type", consts.CmsDocumentType)
	if publicOnly {
		query = query.Where("cat.path_status", consts.StatusEnabled)
	} else {
		query = query.LeftJoin("admin_user creator", "creator.id = cat.created_by AND creator.tenant_id = cat.tenant_id AND creator.deleted_at IS NULL")
		query = systemaccess.ApplyDataScopeModelCondition(query, systemaccess.DataScopeColumns{Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"}, dataScope)
		if status >= 0 {
			query = query.Where("cat.status", status)
		}
	}
	if keyword != "" {
		like := pgmodel.LikeContains(keyword)
		query = query.Where(fieldpolicy.KeywordSQL(ctx, "(cat.name ILIKE ? OR cat.slug ILIKE ?)"), like, like)
	}
	return query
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
