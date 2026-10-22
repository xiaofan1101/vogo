package content

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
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
	"vogo/internal/relations"
	"vogo/internal/service/audituser"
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

func (s *sCms) CategoryList(ctx context.Context, req *model.CmsCategoryListInput) (*model.CmsCategoryListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	dataScope, err := systemservice.Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "cmsCategory", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.CmsCategory.Ctx(ctx).
			As("cat").
			LeftJoin("admin_user creator", "creator.id = cat.created_by AND creator.tenant_id = cat.tenant_id AND creator.deleted_at IS NULL").
			Where("cat.tenant_id", tenantId)
		if req.Keyword != "" {
			keyword := "%" + strings.TrimSpace(req.Keyword) + "%"
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "(cat.name ILIKE ? OR cat.slug ILIKE ?)"), keyword, keyword)
		}
		if req.Type != "" {
			model = model.Where("cat.type", req.Type)
		}
		if req.Status >= 0 {
			model = model.Where("cat.status", req.Status)
		}
		model = createdRange.Apply(model, "cat.created_at")
		return systemservice.ApplyDataScopeModelCondition(model, systemservice.DataScopeColumns{
			Alias:        "creator",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.CmsCategoryItem
	if err := buildModel().
		Fields("cat.id, cat.pid, cat.name, cat.slug, cat.type, cat.status, cat.sort, cat.remark, cat.created_by, cat.updated_by, cat.created_at, cat.updated_at").
		Order("cat.sort ASC, cat.id ASC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CmsCategoryItem{}
	}
	if err := audituser.Fill(ctx, tenantId, items, func(item *model.CmsCategoryItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &model.CmsCategoryListOutput{Items: items, Total: total}, nil
}

func (s *sCms) CategoryEdit(ctx context.Context, req *model.CmsCategoryEditInput) error {
	if err := validateCmsStatus(req.Status, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Name)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if req.Id > 0 {
			if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_category", "cat", req.Id); err != nil {
				return err
			}
			if _, err := lockCmsCategoryTx(ctx, tx, tenantId, req.Id); err != nil {
				return err
			}
		}
		if err := validateCmsCategoryParentTx(ctx, tx, tenantId, req.Pid, req.Id); err != nil {
			return err
		}
		data := do.CmsCategory{
			Pid: req.Pid, Name: req.Name, Slug: slug, Type: req.Type, Status: req.Status,
			Sort: req.Sort, Remark: req.Remark, UpdatedBy: userId,
		}
		if req.Id > 0 {
			result, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{Id: req.Id, TenantId: tenantId}).Data(data).Update()
			if err != nil {
				return err
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if affected != 1 {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "内容分类不存在")
			}
			return nil
		}
		data.Id, data.TenantId, data.CreatedBy = utility.GenID(), tenantId, userId
		_, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
}

type cmsCategoryParent struct {
	Id  int64 `json:"id"`
	Pid int64 `json:"pid"`
}

func lockCmsCategoryTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) (cmsCategoryParent, error) {
	var category cmsCategoryParent
	if err := dao.CmsCategory.Ctx(ctx).TX(tx).Fields("id,pid").
		Where(do.CmsCategory{Id: id, TenantId: tenantId}).LockUpdate().Scan(&category); err != nil && !dbmodel.IsNoRows(err) {
		return cmsCategoryParent{}, err
	}
	if category.Id == 0 {
		return cmsCategoryParent{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "内容分类不存在")
	}
	return category, nil
}

func validateCmsCategoryParentTx(ctx context.Context, tx gdb.TX, tenantId string, parentId, categoryId int64) error {
	for depth := 0; parentId > 0; depth++ {
		if depth >= 64 {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "内容分类层级过深或存在循环")
		}
		if categoryId > 0 && parentId == categoryId {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "内容分类不能形成循环")
		}
		parent, err := lockCmsCategoryTx(ctx, tx, tenantId, parentId)
		if err != nil {
			return err
		}
		parentId = parent.Pid
	}
	return nil
}

func (s *sCms) CategoryDelete(ctx context.Context, ids []int64) error {
	return s.softDelete(ctx, "cms_category", ids)
}

func (s *sCms) CategoryStatus(ctx context.Context, ids []int64, status int) error {
	if err := validateCmsStatus(status, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_category", "cat", id); err != nil {
				return err
			}
			if _, err := lockCmsCategoryTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
			result, err := dao.CmsCategory.Ctx(ctx).TX(tx).
				Where(do.CmsCategory{Id: id, TenantId: tenantId}).
				Data(do.CmsCategory{Status: status, UpdatedBy: userId}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "内容分类不存在")
			}
		}
		return nil
	})
}

func (s *sCms) ArticleList(ctx context.Context, req *model.CmsArticleListInput) (*model.CmsArticleListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return s.articleListForTenant(ctx, nil, tenantId, req.Page, req.PageSize, req.Keyword, req.Type, req.CategoryId, req.Status, false, createdRange, req.Filters)
}

func (s *sCms) ArticleEdit(ctx context.Context, req *model.CmsArticleEditInput) error {
	if err := validateCmsStatus(req.Status, 0, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Title)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if req.CategoryId > 0 {
			if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_category", "cat", req.CategoryId); err != nil {
				return err
			}
			if _, err := lockCmsCategoryTx(ctx, tx, tenantId, req.CategoryId); err != nil {
				return err
			}
		}
		data := do.CmsArticle{
			CategoryId:     req.CategoryId,
			Title:          req.Title,
			Slug:           slug,
			Summary:        req.Summary,
			Content:        req.Content,
			Cover:          req.Cover,
			Type:           req.Type,
			Status:         req.Status,
			Sort:           req.Sort,
			SeoTitle:       req.SeoTitle,
			SeoKeywords:    req.SeoKeywords,
			SeoDescription: req.SeoDescription,
			UpdatedBy:      userId,
		}
		if req.Id > 0 {
			if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_article", "a", req.Id); err != nil {
				return err
			}
			var current struct {
				Id          int64       `json:"id"`
				PublishedAt *gtime.Time `json:"published_at"`
			}
			if err := dao.CmsArticle.Ctx(ctx).TX(tx).
				Fields("id,published_at").
				Where(do.CmsArticle{Id: req.Id, TenantId: tenantId}).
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
				Where(do.CmsArticle{Id: req.Id, TenantId: tenantId}).Data(data).Update()
			if err != nil {
				return err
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
		return err
	})
}

func (s *sCms) ArticleDelete(ctx context.Context, ids []int64) error {
	return s.softDelete(ctx, "cms_article", ids)
}

func (s *sCms) ArticleStatus(ctx context.Context, id int64, status int) error {
	if err := validateCmsStatus(status, 0, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	if err := systemservice.CheckCreatorDataScopeAccess(ctx, "cms_article", "a", id); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	data := do.CmsArticle{Status: status, UpdatedBy: bizctx.UserID(ctx)}
	if status == consts.StatusEnabled {
		var current struct {
			PublishedAt *gtime.Time `json:"published_at"`
		}
		if err := dao.CmsArticle.Ctx(ctx).
			Fields("published_at").
			Where(do.CmsArticle{Id: id, TenantId: tenantId}).
			Scan(&current); err != nil {
			if dbmodel.IsNoRows(err) {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
			}
			return err
		}
		if current.PublishedAt == nil {
			data.PublishedAt = gtime.Now()
		}
	}
	_, err := dao.CmsArticle.Ctx(ctx).
		Where(do.CmsArticle{Id: id, TenantId: tenantId}).
		Data(data).
		Update()
	return err
}

func (s *sCms) PageList(ctx context.Context, req *model.CmsPageListInput) (*model.CmsPageListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	dataScope, err := systemservice.Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "cmsPage", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		pageModel := dao.CmsPage.Ctx(ctx).
			As("p").
			LeftJoin("admin_user creator", "creator.id = p.created_by AND creator.tenant_id = p.tenant_id AND creator.deleted_at IS NULL").
			Where("p.tenant_id", tenantId).
			WhereNull("p.deleted_at")
		if req.Keyword != "" {
			keyword := "%" + strings.TrimSpace(req.Keyword) + "%"
			pageModel = pageModel.Where(fieldpolicy.KeywordSQL(ctx, "(p.title ILIKE ? OR p.slug ILIKE ?)"), keyword, keyword)
		}
		if req.Status >= 0 {
			pageModel = pageModel.Where("p.status", req.Status)
		}
		pageModel = createdRange.Apply(pageModel, "p.created_at")
		return systemservice.ApplyDataScopeModelCondition(pageModel, systemservice.DataScopeColumns{
			Alias:        "creator",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	var items []model.CmsPageItem
	if err := buildModel().
		Fields("p.id,p.title,p.slug,p.status,p.sort,p.seo_title,p.seo_keywords,p.seo_description,p.remark,p.created_by,p.updated_by,p.created_at,p.updated_at").
		Order("p.sort ASC,p.id ASC").
		Limit((req.Page-1)*req.PageSize, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CmsPageItem{}
	}
	if err := audituser.Fill(ctx, tenantId, items, func(item *model.CmsPageItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &model.CmsPageListOutput{Items: items, Total: total}, nil
}

type cmsPageIdentity struct {
	Id   int64  `json:"id"`
	Slug string `json:"slug"`
}

func lockCmsPageTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) (cmsPageIdentity, error) {
	var page cmsPageIdentity
	if err := dao.CmsPage.Ctx(ctx).TX(tx).Fields("id,slug").
		Where(do.CmsPage{Id: id, TenantId: tenantId}).WhereNull("deleted_at").
		LockUpdate().Scan(&page); err != nil && !dbmodel.IsNoRows(err) {
		return cmsPageIdentity{}, err
	}
	if page.Id == 0 {
		return cmsPageIdentity{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面不存在")
	}
	return page, nil
}

func lockCmsPageBySlugTx(ctx context.Context, tx gdb.TX, tenantId, slug string) (cmsPageIdentity, error) {
	var page cmsPageIdentity
	if err := dao.CmsPage.Ctx(ctx).TX(tx).Fields("id,slug").
		Where(do.CmsPage{TenantId: tenantId, Slug: slug}).WhereNull("deleted_at").
		LockUpdate().Scan(&page); err != nil && !dbmodel.IsNoRows(err) {
		return cmsPageIdentity{}, err
	}
	if page.Id == 0 {
		return cmsPageIdentity{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面不存在")
	}
	return page, nil
}

func (s *sCms) PageEdit(ctx context.Context, req *model.CmsPageEditInput) error {
	if err := validateCmsStatus(req.Status, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Title)
	if slug == "" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面标识不能为空")
	}
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		data := do.CmsPage{
			Title: req.Title, Slug: slug, Status: req.Status, Sort: req.Sort,
			SeoTitle: req.SeoTitle, SeoKeywords: req.SeoKeywords,
			SeoDescription: req.SeoDescription, Remark: req.Remark, UpdatedBy: userId,
		}
		if req.Id == 0 {
			data.Id, data.TenantId, data.CreatedBy = utility.GenID(), tenantId, userId
			_, err := dao.CmsPage.Ctx(ctx).TX(tx).Data(data).Insert()
			return err
		}
		if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_page", "p", req.Id); err != nil {
			return err
		}
		current, err := lockCmsPageTx(ctx, tx, tenantId, req.Id)
		if err != nil {
			return err
		}
		result, err := dao.CmsPage.Ctx(ctx).TX(tx).
			Where(do.CmsPage{Id: req.Id, TenantId: tenantId}).Data(data).Update()
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面不存在")
		}
		if current.Slug != slug {
			_, err = dao.CmsBlock.Ctx(ctx).TX(tx).
				Where(do.CmsBlock{TenantId: tenantId, PageSlug: current.Slug}).
				Data(do.CmsBlock{PageSlug: slug, UpdatedBy: userId}).Update()
		}
		return err
	})
}

func (s *sCms) PageDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_page", "p", id); err != nil {
				return err
			}
			if err := deleteCmsPageTx(ctx, tx, tenantId, userId, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sCms) PageStatus(ctx context.Context, ids []int64, status int) error {
	if err := validateCmsStatus(status, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_page", "p", id); err != nil {
				return err
			}
			if _, err := lockCmsPageTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
			result, err := dao.CmsPage.Ctx(ctx).TX(tx).
				Where(do.CmsPage{Id: id, TenantId: tenantId}).
				Data(do.CmsPage{Status: status, UpdatedBy: userId}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面不存在")
			}
		}
		return nil
	})
}

func deleteCmsPageTx(ctx context.Context, tx gdb.TX, tenantId string, userId, id int64) error {
	page, err := lockCmsPageTx(ctx, tx, tenantId, id)
	if err != nil {
		return err
	}
	blocks, err := dao.CmsBlock.Ctx(ctx).TX(tx).
		Where(do.CmsBlock{TenantId: tenantId, PageSlug: page.Slug}).WhereNull("deleted_at").Count()
	if err != nil {
		return err
	}
	if blocks > 0 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面仍有区块引用，不能删除")
	}
	if _, err = dao.CmsPage.Ctx(ctx).TX(tx).
		Where(do.CmsPage{Id: id, TenantId: tenantId}).
		Data(do.CmsPage{DeletedBy: userId}).Update(); err != nil {
		return err
	}
	_, err = dao.CmsPage.Ctx(ctx).TX(tx).Where(do.CmsPage{Id: id, TenantId: tenantId}).Delete()
	return err
}

func (s *sCms) BlockList(ctx context.Context, req *model.CmsBlockListInput) (*model.CmsBlockListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	dataScope, err := systemservice.Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "cmsBlock", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.CmsBlock.Ctx(ctx).
			As("b").
			LeftJoin("admin_user creator", "creator.id = b.created_by AND creator.tenant_id = b.tenant_id AND creator.deleted_at IS NULL").
			Where("b.tenant_id", tenantId)
		if req.PageSlug != "" {
			model = model.Where("b.page_slug", req.PageSlug)
		}
		if req.Keyword != "" {
			keyword := "%" + strings.TrimSpace(req.Keyword) + "%"
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "(b.title ILIKE ? OR b.code ILIKE ?)"), keyword, keyword)
		}
		if req.Status >= 0 {
			model = model.Where("b.status", req.Status)
		}
		model = createdRange.Apply(model, "b.created_at")
		return systemservice.ApplyDataScopeModelCondition(model, systemservice.DataScopeColumns{
			Alias:        "creator",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.CmsBlockItem
	if err := buildModel().
		Fields("b.id, b.page_slug, b.code, b.title, b.subtitle, b.content, b.image, b.link_url, b.extra, b.status, b.sort, b.created_by, b.updated_by, b.created_at, b.updated_at").
		Order("b.sort ASC, b.id ASC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	normalizeCmsBlockItems(items)
	if err := audituser.Fill(ctx, tenantId, items, func(item *model.CmsBlockItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &model.CmsBlockListOutput{Items: items, Total: total}, nil
}

func (s *sCms) BlockEdit(ctx context.Context, req *model.CmsBlockEditInput) error {
	if err := validateCmsStatus(req.Status, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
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
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := lockCmsPageBySlugTx(ctx, tx, tenantId, pageSlug); err != nil {
			return err
		}
		data := do.CmsBlock{
			PageSlug: pageSlug, Code: code, Title: req.Title, Subtitle: req.Subtitle,
			Content: req.Content, Image: req.Image, LinkUrl: req.LinkUrl,
			Extra: gjson.New(string(extraBytes)), Status: req.Status, Sort: req.Sort,
			UpdatedBy: userId,
		}
		if req.Id == 0 {
			data.Id, data.TenantId, data.CreatedBy = utility.GenID(), tenantId, userId
			_, err := dao.CmsBlock.Ctx(ctx).TX(tx).Data(data).Insert()
			return err
		}
		if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_block", "b", req.Id); err != nil {
			return err
		}
		var current struct {
			Id int64 `json:"id"`
		}
		if err := dao.CmsBlock.Ctx(ctx).TX(tx).Fields("id").
			Where(do.CmsBlock{Id: req.Id, TenantId: tenantId}).WhereNull("deleted_at").
			LockUpdate().Scan(&current); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if current.Id == 0 {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面区块不存在")
		}
		result, err := dao.CmsBlock.Ctx(ctx).TX(tx).
			Where(do.CmsBlock{Id: req.Id, TenantId: tenantId}).Data(data).Update()
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面区块不存在")
		}
		return nil
	})
}

func (s *sCms) BlockDelete(ctx context.Context, ids []int64) error {
	return s.softDelete(ctx, "cms_block", ids)
}

func (s *sCms) BlockStatus(ctx context.Context, ids []int64, status int) error {
	if err := validateCmsStatus(status, consts.StatusEnabled, consts.StatusDisabled); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_block", "b", id); err != nil {
				return err
			}
			var current struct {
				Id int64 `json:"id"`
			}
			if err := dao.CmsBlock.Ctx(ctx).TX(tx).Fields("id").
				Where(do.CmsBlock{Id: id, TenantId: tenantId}).WhereNull("deleted_at").
				LockUpdate().Scan(&current); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if current.Id == 0 {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面区块不存在")
			}
			result, err := dao.CmsBlock.Ctx(ctx).TX(tx).
				Where(do.CmsBlock{Id: id, TenantId: tenantId}).
				Data(do.CmsBlock{Status: status, UpdatedBy: userId}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "页面区块不存在")
			}
		}
		return nil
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
		list, err := s.articleListForTenant(ctx, tx, site.TenantId, 1, 6, "", "", 0, 1, true, listfilter.ListCreatedRange{})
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
		output, err = s.articleListForTenant(ctx, tx, site.TenantId, input.Page, input.PageSize, input.Keyword, input.Type, 0, 1, true, listfilter.ListCreatedRange{})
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
			Where("a.status", 1)
		if input.Id > 0 {
			model = model.Where("a.id", input.Id)
		} else if input.Slug != "" {
			model = model.Where("a.slug", normalizeCmsSlug(input.Slug))
		} else {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
		}
		if err := model.
			Fields(cmsArticleListFields()).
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
		if articleType != "" {
			model = model.Where("a.type", articleType)
		}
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
		Fields(cmsArticleListFields()).
		Order("a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC").
		Limit(offset, pageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CmsArticleItem{}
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

func cmsArticleListFields() string {
	return `a.id, a.category_id, COALESCE(c.name, '') AS category_name,
		a.title, a.slug, a.summary, a.content, a.cover, a.type, a.status, a.sort,
		a.seo_title, a.seo_keywords, a.seo_description, a.published_at,
		a.created_by, a.updated_by, a.created_at, a.updated_at`
}

func (s *sCms) softDelete(ctx context.Context, table string, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, table, "target", id); err != nil {
				return err
			}
			switch table {
			case "cms_category":
				if err := deleteCmsCategoryTx(ctx, tx, tenantId, userId, id); err != nil {
					return err
				}
			case "cms_article":
				if err := softDeleteCmsArticleTx(ctx, tx, tenantId, userId, id); err != nil {
					return err
				}
			case "cms_block":
				if err := softDeleteCmsBlockTx(ctx, tx, tenantId, userId, id); err != nil {
					return err
				}
			default:
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "无效的数据表")
			}
		}
		return nil
	})
}

func deleteCmsCategoryTx(ctx context.Context, tx gdb.TX, tenantId string, userId, id int64) error {
	if _, err := lockCmsCategoryTx(ctx, tx, tenantId, id); err != nil {
		return err
	}
	children, err := dao.CmsCategory.Ctx(ctx).TX(tx).
		Where(do.CmsCategory{TenantId: tenantId, Pid: id}).Count()
	if err != nil {
		return err
	}
	if children > 0 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "请先删除子分类")
	}
	articles, err := dao.CmsArticle.Ctx(ctx).TX(tx).
		Where(do.CmsArticle{TenantId: tenantId, CategoryId: id}).Count()
	if err != nil {
		return err
	}
	if articles > 0 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "分类仍有文章引用，不能删除")
	}
	if _, err = dao.CmsCategory.Ctx(ctx).TX(tx).
		Where(do.CmsCategory{Id: id, TenantId: tenantId}).
		Data(do.CmsCategory{DeletedBy: userId}).
		Update(); err != nil {
		return err
	}
	_, err = dao.CmsCategory.Ctx(ctx).TX(tx).Where(do.CmsCategory{Id: id, TenantId: tenantId}).Delete()
	return err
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

func softDeleteCmsBlockTx(ctx context.Context, tx gdb.TX, tenantId string, userId, id int64) error {
	return relations.SoftDeleteNaturalChildTx(ctx, tx, "cms_block", id)
}

func normalizeCmsBlockItems(items []model.CmsBlockItem) {
	for i := range items {
		if items[i].Extra == nil {
			items[i].Extra = map[string]interface{}{}
		}
	}
}

func portalHostFromRequest(ctx context.Context) string {
	return bizctx.Host(ctx)
}
